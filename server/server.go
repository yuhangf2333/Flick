package main

import (
	"context"
	"crypto/rand"
	"crypto/sha256"
	"database/sql"
	"encoding/base64"
	"encoding/json"
	"errors"
	"log/slog"
	"net"
	"net/http"
	"strings"
	"sync"
	"time"
)

const (
	sessionTTL     = 180 * 24 * time.Hour
	sessionRefresh = 24 * time.Hour // how stale last_used_at may get before we write it
)

type server struct {
	cfg    config
	db     *sql.DB
	mail   mailer
	google tokenVerifier
	now    func() time.Time
	limits *limiter
}

func newServer(cfg config, db *sql.DB, m mailer, g tokenVerifier) *server {
	return &server{cfg: cfg, db: db, mail: m, google: g, now: time.Now, limits: newLimiter()}
}

func (s *server) routes() http.Handler {
	mux := http.NewServeMux()
	mux.HandleFunc("GET /healthz", func(w http.ResponseWriter, r *http.Request) {
		if err := s.db.PingContext(r.Context()); err != nil {
			http.Error(w, "db", http.StatusServiceUnavailable)
			return
		}
		w.Write([]byte("ok\n"))
	})
	mux.HandleFunc("POST /v1/auth/email/start", s.emailStart)
	mux.HandleFunc("POST /v1/auth/email/verify", s.emailVerify)
	mux.HandleFunc("POST /v1/auth/google", s.googleLogin)
	mux.HandleFunc("POST /v1/auth/logout", s.authed(s.logout))
	mux.HandleFunc("GET /v1/me", s.authed(s.me))
	mux.HandleFunc("DELETE /v1/me", s.authed(s.deleteMe))
	mux.HandleFunc("POST /v1/sync", s.authed(s.sync))
	return securityHeaders(mux)
}

func securityHeaders(h http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("X-Content-Type-Options", "nosniff")
		w.Header().Set("Cache-Control", "no-store")
		h.ServeHTTP(w, r)
	})
}

// janitor drops expired codes, sessions and rate-limit buckets.
func (s *server) janitor(ctx context.Context) {
	t := time.NewTicker(10 * time.Minute)
	defer t.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-t.C:
		}
		now := s.now().Unix()
		s.db.ExecContext(ctx, "DELETE FROM login_codes WHERE expires_at < ?", now)
		s.db.ExecContext(ctx, "DELETE FROM sessions WHERE expires_at < ?", now)
		s.db.ExecContext(ctx, "DELETE FROM mail_days WHERE day < ?", s.now().AddDate(0, 0, -40).UTC().Format(time.DateOnly))
		s.limits.sweep(s.now())
	}
}

// ---- sessions ----

type ctxKey struct{}

type account struct {
	ID    int64  `json:"id"`
	Email string `json:"email"`
	// Google is whether a Google account is linked.
	Google bool `json:"google"`
}

func newToken() (token string, hash []byte) {
	b := make([]byte, 32)
	rand.Read(b)
	token = "fl_" + base64.RawURLEncoding.EncodeToString(b)
	return token, hashToken(token)
}

func hashToken(token string) []byte {
	h := sha256.Sum256([]byte(token))
	return h[:]
}

func (s *server) createSession(ctx context.Context, userID int64, device string) (string, error) {
	token, hash := newToken()
	now := s.now()
	_, err := s.db.ExecContext(ctx,
		"INSERT INTO sessions (token_hash, user_id, device, created_at, last_used_at, expires_at) VALUES (?, ?, ?, ?, ?, ?)",
		hash, userID, clip(device, 80), now.Unix(), now.Unix(), now.Add(sessionTTL).Unix())
	return token, err
}

type session struct {
	hash   []byte
	userID int64
}

func (s *server) authed(h func(http.ResponseWriter, *http.Request, session)) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		token, ok := strings.CutPrefix(r.Header.Get("Authorization"), "Bearer ")
		if !ok || !strings.HasPrefix(token, "fl_") || len(token) > 100 {
			writeError(w, http.StatusUnauthorized, "unauthorized")
			return
		}
		sess := session{hash: hashToken(token)}
		var lastUsed, expires int64
		err := s.db.QueryRowContext(r.Context(),
			"SELECT user_id, last_used_at, expires_at FROM sessions WHERE token_hash = ?", sess.hash).
			Scan(&sess.userID, &lastUsed, &expires)
		now := s.now()
		if errors.Is(err, sql.ErrNoRows) || (err == nil && expires < now.Unix()) {
			writeError(w, http.StatusUnauthorized, "unauthorized")
			return
		}
		if err != nil {
			s.internal(w, err)
			return
		}
		// Sliding expiry, written at most once a day per session.
		if now.Unix()-lastUsed > int64(sessionRefresh/time.Second) {
			s.db.ExecContext(r.Context(), "UPDATE sessions SET last_used_at = ?, expires_at = ? WHERE token_hash = ?",
				now.Unix(), now.Add(sessionTTL).Unix(), sess.hash)
		}
		h(w, r, sess)
	}
}

func (s *server) account(ctx context.Context, userID int64) (account, error) {
	var a account
	var sub sql.NullString
	err := s.db.QueryRowContext(ctx, "SELECT id, email, google_sub FROM users WHERE id = ?", userID).Scan(&a.ID, &a.Email, &sub)
	a.Google = sub.Valid
	return a, err
}

type loginResponse struct {
	Token   string  `json:"token"`
	Account account `json:"account"`
}

func (s *server) finishLogin(w http.ResponseWriter, r *http.Request, userID int64, device string) {
	token, err := s.createSession(r.Context(), userID, device)
	if err != nil {
		s.internal(w, err)
		return
	}
	a, err := s.account(r.Context(), userID)
	if err != nil {
		s.internal(w, err)
		return
	}
	writeJSON(w, http.StatusOK, loginResponse{Token: token, Account: a})
}

func (s *server) me(w http.ResponseWriter, r *http.Request, sess session) {
	a, err := s.account(r.Context(), sess.userID)
	if err != nil {
		s.internal(w, err)
		return
	}
	writeJSON(w, http.StatusOK, a)
}

func (s *server) logout(w http.ResponseWriter, r *http.Request, sess session) {
	if _, err := s.db.ExecContext(r.Context(), "DELETE FROM sessions WHERE token_hash = ?", sess.hash); err != nil {
		s.internal(w, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

// deleteMe removes the account, its sessions and all synced data.
func (s *server) deleteMe(w http.ResponseWriter, r *http.Request, sess session) {
	if _, err := s.db.ExecContext(r.Context(), "DELETE FROM users WHERE id = ?", sess.userID); err != nil {
		s.internal(w, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

// ---- helpers ----

func writeJSON(w http.ResponseWriter, status int, v any) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.WriteHeader(status)
	json.NewEncoder(w).Encode(v)
}

func writeError(w http.ResponseWriter, status int, code string) {
	writeJSON(w, status, map[string]string{"error": code})
}

func (s *server) internal(w http.ResponseWriter, err error) {
	slog.Error("request failed", "err", err)
	writeError(w, http.StatusInternalServerError, "internal")
}

// readJSON decodes a small JSON body, rejecting unknown fields.
func readJSON(w http.ResponseWriter, r *http.Request, limit int64, v any) bool {
	dec := json.NewDecoder(http.MaxBytesReader(w, r.Body, limit))
	dec.DisallowUnknownFields()
	if err := dec.Decode(v); err != nil {
		writeError(w, http.StatusBadRequest, "bad_request")
		return false
	}
	return true
}

func (s *server) clientIP(r *http.Request) string {
	if s.cfg.ClientIPHeader != "" {
		if v := strings.TrimSpace(r.Header.Get(s.cfg.ClientIPHeader)); v != "" {
			return v
		}
	}
	host, _, err := net.SplitHostPort(r.RemoteAddr)
	if err != nil {
		return r.RemoteAddr
	}
	return host
}

func clip(s string, n int) string {
	if len(s) <= n {
		return s
	}
	return strings.ToValidUTF8(s[:n], "")
}

// ---- rate limiting ----

// limiter counts events per key in fixed windows. It lives in memory, which
// is fine for one process; a restart only forgives a few counts.
type limiter struct {
	mu      sync.Mutex
	buckets map[string]*bucket
}

type bucket struct {
	start time.Time
	n     int
}

func newLimiter() *limiter { return &limiter{buckets: map[string]*bucket{}} }

// allow records one event and reports whether key stayed within max per window.
func (l *limiter) allow(key string, max int, window time.Duration, now time.Time) bool {
	l.mu.Lock()
	defer l.mu.Unlock()
	b := l.buckets[key]
	if b == nil || now.Sub(b.start) >= window {
		b = &bucket{start: now}
		l.buckets[key] = b
	}
	b.n++
	return b.n <= max
}

func (l *limiter) sweep(now time.Time) {
	l.mu.Lock()
	defer l.mu.Unlock()
	for k, b := range l.buckets {
		if now.Sub(b.start) > 24*time.Hour {
			delete(l.buckets, k)
		}
	}
}
