package main

import (
	"context"
	"crypto/hmac"
	"crypto/rand"
	"crypto/sha256"
	"database/sql"
	"errors"
	"fmt"
	"math/big"
	"net/http"
	"net/mail"
	"strings"
	"time"
)

const (
	codeTTL         = 10 * time.Minute
	codeResendAfter = 60 * time.Second
	codeMaxAttempts = 5
)

func normalizeEmail(s string) (string, bool) {
	s = strings.ToLower(strings.TrimSpace(s))
	if len(s) > 254 || strings.ContainsAny(s, " <>\r\n") {
		return "", false
	}
	a, err := mail.ParseAddress(s)
	if err != nil || a.Address != s || !strings.Contains(s[strings.LastIndexByte(s, '@')+1:], ".") {
		return "", false
	}
	return s, true
}

func (s *server) codeHash(email, code string) []byte {
	m := hmac.New(sha256.New, s.cfg.Secret)
	m.Write([]byte(email + "\x00" + code))
	return m.Sum(nil)
}

// emailStart sends a six-digit code. It answers the same way whether or not
// the address has an account.
func (s *server) emailStart(w http.ResponseWriter, r *http.Request) {
	var req struct {
		Email string `json:"email"`
	}
	if !readJSON(w, r, 1<<10, &req) {
		return
	}
	email, ok := normalizeEmail(req.Email)
	if !ok {
		writeError(w, http.StatusBadRequest, "invalid_email")
		return
	}
	now := s.now()
	ip := s.clientIP(r)
	if !s.limits.allow("start-ip:"+ip, 10, time.Hour, now) ||
		!s.limits.allow("start-email:"+email, 6, 24*time.Hour, now) {
		writeError(w, http.StatusTooManyRequests, "rate_limited")
		return
	}

	var sentAt int64
	err := s.db.QueryRowContext(r.Context(), "SELECT sent_at FROM login_codes WHERE email = ?", email).Scan(&sentAt)
	if err != nil && !errors.Is(err, sql.ErrNoRows) {
		s.internal(w, err)
		return
	}
	if err == nil && now.Unix()-sentAt < int64(codeResendAfter/time.Second) {
		writeError(w, http.StatusTooManyRequests, "wait_before_resend")
		return
	}
	if ok, err := s.reserveMail(r.Context(), now); err != nil {
		s.internal(w, err)
		return
	} else if !ok {
		// The free mail quota is used up for today. Google login still works.
		writeError(w, http.StatusServiceUnavailable, "mail_quota")
		return
	}

	n, _ := rand.Int(rand.Reader, big.NewInt(1_000_000))
	code := fmt.Sprintf("%06d", n.Int64())
	_, err = s.db.ExecContext(r.Context(), `
		INSERT INTO login_codes (email, code_hash, sent_at, expires_at, attempts) VALUES (?, ?, ?, ?, 0)
		ON CONFLICT (email) DO UPDATE SET code_hash = excluded.code_hash, sent_at = excluded.sent_at,
			expires_at = excluded.expires_at, attempts = 0`,
		email, s.codeHash(email, code), now.Unix(), now.Add(codeTTL).Unix())
	if err != nil {
		s.internal(w, err)
		return
	}
	ctx, cancel := context.WithTimeout(context.WithoutCancel(r.Context()), 15*time.Second)
	defer cancel()
	if err := s.mail.sendCode(ctx, email, code); err != nil {
		s.db.ExecContext(ctx, "DELETE FROM login_codes WHERE email = ?", email)
		s.internal(w, fmt.Errorf("send mail: %w", err))
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"expires_in": int(codeTTL / time.Second), "resend_after": int(codeResendAfter / time.Second)})
}

// reserveMail counts one email against today's cap, so an attack cannot run
// up the mail bill or burn the free tier.
func (s *server) reserveMail(ctx context.Context, now time.Time) (bool, error) {
	day := now.UTC().Format(time.DateOnly)
	var sent int
	err := s.db.QueryRowContext(ctx, `
		INSERT INTO mail_days (day, sent) VALUES (?, 1)
		ON CONFLICT (day) DO UPDATE SET sent = sent + 1 RETURNING sent`, day).Scan(&sent)
	if err != nil {
		return false, err
	}
	return sent <= s.cfg.MailDailyLimit, nil
}

func (s *server) emailVerify(w http.ResponseWriter, r *http.Request) {
	var req struct {
		Email  string `json:"email"`
		Code   string `json:"code"`
		Device string `json:"device"`
	}
	if !readJSON(w, r, 1<<10, &req) {
		return
	}
	email, ok := normalizeEmail(req.Email)
	code := strings.TrimSpace(req.Code)
	if !ok || len(code) != 6 {
		writeError(w, http.StatusBadRequest, "invalid_code")
		return
	}
	now := s.now()
	if !s.limits.allow("verify-ip:"+s.clientIP(r), 30, time.Hour, now) {
		writeError(w, http.StatusTooManyRequests, "rate_limited")
		return
	}

	tx, err := s.db.BeginTx(r.Context(), nil)
	if err != nil {
		s.internal(w, err)
		return
	}
	defer tx.Rollback()
	var hash []byte
	var expires int64
	var attempts int
	err = tx.QueryRow("SELECT code_hash, expires_at, attempts FROM login_codes WHERE email = ?", email).Scan(&hash, &expires, &attempts)
	if errors.Is(err, sql.ErrNoRows) || (err == nil && (expires < now.Unix() || attempts >= codeMaxAttempts)) {
		writeError(w, http.StatusBadRequest, "invalid_code")
		return
	}
	if err != nil {
		s.internal(w, err)
		return
	}
	if !hmac.Equal(hash, s.codeHash(email, code)) {
		tx.Exec("UPDATE login_codes SET attempts = attempts + 1 WHERE email = ?", email)
		if err := tx.Commit(); err != nil {
			s.internal(w, err)
			return
		}
		writeError(w, http.StatusBadRequest, "invalid_code")
		return
	}
	if _, err := tx.Exec("DELETE FROM login_codes WHERE email = ?", email); err != nil {
		s.internal(w, err)
		return
	}
	var userID int64
	err = tx.QueryRow(`INSERT INTO users (email, created_at) VALUES (?, ?)
		ON CONFLICT (email) DO UPDATE SET email = email RETURNING id`, email, now.Unix()).Scan(&userID)
	if err == nil {
		err = tx.Commit()
	}
	if err != nil {
		s.internal(w, err)
		return
	}
	s.finishLogin(w, r, userID, req.Device)
}

// googleLogin accepts an ID token from Google Sign-In on the device. An
// account with the same verified email is linked rather than duplicated.
func (s *server) googleLogin(w http.ResponseWriter, r *http.Request) {
	var req struct {
		IDToken string `json:"id_token"`
		Device  string `json:"device"`
	}
	if !readJSON(w, r, 8<<10, &req) {
		return
	}
	now := s.now()
	if !s.limits.allow("google-ip:"+s.clientIP(r), 30, time.Hour, now) {
		writeError(w, http.StatusTooManyRequests, "rate_limited")
		return
	}
	claims, err := s.google.verify(r.Context(), req.IDToken)
	if err != nil {
		writeError(w, http.StatusUnauthorized, "invalid_google_token")
		return
	}
	email, ok := normalizeEmail(claims.Email)
	if !ok || !claims.EmailVerified {
		writeError(w, http.StatusUnauthorized, "google_email_unverified")
		return
	}

	tx, err := s.db.BeginTx(r.Context(), nil)
	if err != nil {
		s.internal(w, err)
		return
	}
	defer tx.Rollback()
	var userID int64
	err = tx.QueryRow("SELECT id FROM users WHERE google_sub = ?", claims.Subject).Scan(&userID)
	if errors.Is(err, sql.ErrNoRows) {
		err = tx.QueryRow(`INSERT INTO users (email, google_sub, created_at) VALUES (?, ?, ?)
			ON CONFLICT (email) DO UPDATE SET google_sub = excluded.google_sub
			WHERE users.google_sub IS NULL RETURNING id`, email, claims.Subject, now.Unix()).Scan(&userID)
		if errors.Is(err, sql.ErrNoRows) {
			// The email belongs to an account already tied to another Google account.
			writeError(w, http.StatusConflict, "email_linked_to_other_google")
			return
		}
	}
	if err == nil {
		err = tx.Commit()
	}
	if err != nil {
		s.internal(w, err)
		return
	}
	s.finishLogin(w, r, userID, req.Device)
}
