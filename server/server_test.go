package main

import (
	"bytes"
	"compress/gzip"
	"context"
	"crypto"
	"crypto/rand"
	"crypto/rsa"
	"crypto/sha256"
	"encoding/base64"
	"encoding/json"
	"fmt"
	"math/big"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"
)

type fakeMail struct {
	mu    sync.Mutex
	codes map[string]string
}

func (m *fakeMail) sendCode(_ context.Context, to, code string) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.codes[to] = code
	return nil
}

type harness struct {
	t    *testing.T
	s    *server
	h    http.Handler
	mail *fakeMail
	now  time.Time
}

func newHarness(t *testing.T, g tokenVerifier) *harness {
	t.Helper()
	db, err := openDB(filepath.Join(t.TempDir(), "flick.db"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { db.Close() })
	cfg := config{Secret: bytes.Repeat([]byte("k"), 32), MailDailyLimit: 1000, MaxRecords: 100}
	h := &harness{t: t, mail: &fakeMail{codes: map[string]string{}}, now: time.Date(2026, 12, 1, 8, 0, 0, 0, time.UTC)}
	h.s = newServer(cfg, db, h.mail, g)
	h.s.now = func() time.Time { return h.now }
	h.h = h.s.routes()
	return h
}

func (h *harness) do(method, path, token string, body any) (int, map[string]any) {
	h.t.Helper()
	var r *http.Request
	if body != nil {
		b, _ := json.Marshal(body)
		r = httptest.NewRequest(method, path, bytes.NewReader(b))
	} else {
		r = httptest.NewRequest(method, path, nil)
	}
	if token != "" {
		r.Header.Set("Authorization", "Bearer "+token)
	}
	w := httptest.NewRecorder()
	h.h.ServeHTTP(w, r)
	var out map[string]any
	json.Unmarshal(w.Body.Bytes(), &out)
	return w.Code, out
}

func (h *harness) login(email string) string {
	h.t.Helper()
	if code, out := h.do("POST", "/v1/auth/email/start", "", map[string]string{"email": email}); code != 200 {
		h.t.Fatalf("start: %d %v", code, out)
	}
	code, out := h.do("POST", "/v1/auth/email/verify", "", map[string]string{"email": email, "code": h.mail.codes[strings.ToLower(email)]})
	if code != 200 {
		h.t.Fatalf("verify: %d %v", code, out)
	}
	return out["token"].(string)
}

func TestEmailLogin(t *testing.T) {
	h := newHarness(t, nil)
	if code, _ := h.do("POST", "/v1/auth/email/start", "", map[string]string{"email": "not an email"}); code != 400 {
		t.Fatalf("bad email accepted: %d", code)
	}
	token := h.login("Ann@Example.com")
	code, me := h.do("GET", "/v1/me", token, nil)
	if code != 200 || me["email"] != "ann@example.com" {
		t.Fatalf("me: %d %v", code, me)
	}
	// Logging in again reaches the same account.
	h.now = h.now.Add(2 * time.Minute)
	token2 := h.login("ann@example.com")
	_, me2 := h.do("GET", "/v1/me", token2, nil)
	if me2["id"] != me["id"] {
		t.Fatalf("second login made a new account: %v vs %v", me2, me)
	}
	if code, _ := h.do("POST", "/v1/auth/logout", token, nil); code != 204 {
		t.Fatalf("logout: %d", code)
	}
	if code, _ := h.do("GET", "/v1/me", token, nil); code != 401 {
		t.Fatalf("token works after logout: %d", code)
	}
	if code, _ := h.do("GET", "/v1/me", token2, nil); code != 200 {
		t.Fatalf("other session logged out too: %d", code)
	}
}

func TestEmailCodeLimits(t *testing.T) {
	h := newHarness(t, nil)
	email := "bob@example.com"
	h.do("POST", "/v1/auth/email/start", "", map[string]string{"email": email})
	if code, out := h.do("POST", "/v1/auth/email/start", "", map[string]string{"email": email}); code != 429 {
		t.Fatalf("resend within a minute: %d %v", code, out)
	}
	right := h.mail.codes[email]
	wrong := "000000"
	if right == wrong {
		wrong = "111111"
	}
	for range codeMaxAttempts {
		if code, _ := h.do("POST", "/v1/auth/email/verify", "", map[string]string{"email": email, "code": wrong}); code != 400 {
			t.Fatalf("wrong code accepted: %d", code)
		}
	}
	if code, _ := h.do("POST", "/v1/auth/email/verify", "", map[string]string{"email": email, "code": right}); code != 400 {
		t.Fatalf("right code accepted after too many attempts: %d", code)
	}
	// Expired codes fail.
	h.now = h.now.Add(2 * time.Minute)
	h.do("POST", "/v1/auth/email/start", "", map[string]string{"email": email})
	h.now = h.now.Add(codeTTL + time.Second)
	if code, _ := h.do("POST", "/v1/auth/email/verify", "", map[string]string{"email": email, "code": h.mail.codes[email]}); code != 400 {
		t.Fatalf("expired code accepted: %d", code)
	}
	// A code works once.
	h.now = h.now.Add(2 * time.Minute)
	h.do("POST", "/v1/auth/email/start", "", map[string]string{"email": email})
	body := map[string]string{"email": email, "code": h.mail.codes[email]}
	if code, _ := h.do("POST", "/v1/auth/email/verify", "", body); code != 200 {
		t.Fatalf("fresh code: %d", code)
	}
	if code, _ := h.do("POST", "/v1/auth/email/verify", "", body); code != 400 {
		t.Fatalf("code reused: %d", code)
	}
}

func TestMailDailyCap(t *testing.T) {
	h := newHarness(t, nil)
	h.s.cfg.MailDailyLimit = 2
	for i := range 3 {
		code, _ := h.do("POST", "/v1/auth/email/start", "", map[string]string{"email": fmt.Sprintf("u%d@example.com", i)})
		if want := map[bool]int{true: 200, false: 503}[i < 2]; code != want {
			t.Fatalf("mail %d: got %d want %d", i, code, want)
		}
	}
}

// ---- Google ----

type fakeGoogle struct {
	key    *rsa.PrivateKey
	certs  *httptest.Server
	client string
}

func newFakeGoogle(t *testing.T) (*fakeGoogle, *googleVerifier) {
	key, _ := rsa.GenerateKey(rand.Reader, 2048)
	g := &fakeGoogle{key: key, client: "app.apps.googleusercontent.com"}
	g.certs = httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Cache-Control", "public, max-age=3600")
		json.NewEncoder(w).Encode(map[string]any{"keys": []map[string]string{{
			"kid": "k1", "kty": "RSA", "alg": "RS256",
			"n": base64.RawURLEncoding.EncodeToString(key.N.Bytes()),
			"e": base64.RawURLEncoding.EncodeToString(big.NewInt(int64(key.E)).Bytes()),
		}}})
	}))
	t.Cleanup(g.certs.Close)
	v := newGoogleVerifier([]string{g.client})
	v.certsURL = g.certs.URL
	return g, v
}

func (g *fakeGoogle) token(claims map[string]any) string {
	enc := func(v any) string { b, _ := json.Marshal(v); return base64.RawURLEncoding.EncodeToString(b) }
	signed := enc(map[string]string{"alg": "RS256", "kid": "k1", "typ": "JWT"}) + "." + enc(claims)
	d := sha256.Sum256([]byte(signed))
	sig, _ := rsa.SignPKCS1v15(rand.Reader, g.key, crypto.SHA256, d[:])
	return signed + "." + base64.RawURLEncoding.EncodeToString(sig)
}

func TestGoogleLogin(t *testing.T) {
	g, v := newFakeGoogle(t)
	h := newHarness(t, v)
	v.now = func() time.Time { return h.now }
	claims := func(sub, email, aud string) map[string]any {
		return map[string]any{"iss": "https://accounts.google.com", "aud": aud, "sub": sub, "email": email,
			"email_verified": true, "iat": h.now.Unix(), "exp": h.now.Add(time.Hour).Unix()}
	}

	// An existing email account gets linked, not duplicated.
	emailToken := h.login("cat@example.com")
	_, before := h.do("GET", "/v1/me", emailToken, nil)
	code, out := h.do("POST", "/v1/auth/google", "", map[string]string{"id_token": g.token(claims("g-1", "Cat@example.com", g.client))})
	if code != 200 {
		t.Fatalf("google: %d %v", code, out)
	}
	acct := out["account"].(map[string]any)
	if acct["id"] != before["id"] || acct["google"] != true {
		t.Fatalf("not linked: %v vs %v", acct, before)
	}

	// A second Google account cannot take over the same email.
	if code, _ := h.do("POST", "/v1/auth/google", "", map[string]string{"id_token": g.token(claims("g-2", "cat@example.com", g.client))}); code != 409 {
		t.Fatalf("second google account on same email: %d", code)
	}

	bad := []map[string]any{
		claims("g-3", "dog@example.com", "someone-else"),
		func() map[string]any {
			c := claims("g-3", "dog@example.com", g.client)
			c["exp"] = h.now.Add(-time.Hour).Unix()
			return c
		}(),
		func() map[string]any { c := claims("g-3", "dog@example.com", g.client); c["iss"] = "evil"; return c }(),
		func() map[string]any {
			c := claims("g-3", "dog@example.com", g.client)
			c["email_verified"] = false
			return c
		}(),
	}
	for i, c := range bad {
		if code, _ := h.do("POST", "/v1/auth/google", "", map[string]string{"id_token": g.token(c)}); code/100 != 4 {
			t.Fatalf("bad token %d accepted: %d", i, code)
		}
	}
	// Tampered payload fails the signature.
	tok := g.token(claims("g-3", "dog@example.com", g.client))
	parts := strings.Split(tok, ".")
	forged, _ := json.Marshal(claims("g-1", "cat@example.com", g.client))
	parts[1] = base64.RawURLEncoding.EncodeToString(forged)
	if code, _ := h.do("POST", "/v1/auth/google", "", map[string]string{"id_token": strings.Join(parts, ".")}); code != 401 {
		t.Fatalf("forged token accepted: %d", code)
	}
}

// ---- sync ----

func ch(collection, key, value string, at int64) change {
	return change{Collection: collection, Key: key, Value: json.RawMessage(value), UpdatedAt: at}
}

func (h *harness) sync(token string, cursor int64, changes ...change) (int, syncResponse) {
	h.t.Helper()
	b, _ := json.Marshal(syncRequest{Cursor: cursor, Changes: changes})
	r := httptest.NewRequest("POST", "/v1/sync", bytes.NewReader(b))
	r.Header.Set("Authorization", "Bearer "+token)
	w := httptest.NewRecorder()
	h.h.ServeHTTP(w, r)
	var resp syncResponse
	json.Unmarshal(w.Body.Bytes(), &resp)
	return w.Code, resp
}

func TestSyncTwoDevices(t *testing.T) {
	h := newHarness(t, nil)
	a := h.login("sync@example.com")
	h.now = h.now.Add(time.Minute)
	b := h.login("sync@example.com")
	ms := h.now.UnixMilli()

	code, ra := h.sync(a, 0, ch("card", "g1:0", `{"due":1}`, ms), ch("card", "g2:0", `{"due":2}`, ms))
	if code != 200 || len(ra.Changes) != 0 || ra.Cursor != 2 {
		t.Fatalf("push: %d %+v", code, ra)
	}
	_, rb := h.sync(b, 0, ch("card", "g1:0", `{"due":9}`, ms+10))
	if rb.Cursor != 3 || len(rb.Changes) != 1 || rb.Changes[0].Key != "g2:0" {
		t.Fatalf("device b pull: %+v", rb)
	}
	// Device a gets b's newer edit; its own older edit of g1 loses.
	_, ra = h.sync(a, ra.Cursor, ch("card", "g1:0", `{"due":5}`, ms+5))
	if len(ra.Changes) != 1 || string(ra.Changes[0].Value) != `{"due":9}` {
		t.Fatalf("lww: %+v", ra)
	}
	// A deletion propagates as a tombstone.
	_, ra = h.sync(a, ra.Cursor, change{Collection: "card", Key: "g2:0", UpdatedAt: ms + 20, Deleted: true})
	_, rb = h.sync(b, rb.Cursor)
	if len(rb.Changes) != 1 || !rb.Changes[0].Deleted || rb.Changes[0].Value != nil {
		t.Fatalf("tombstone: %+v", rb)
	}
	if ra.Cursor != rb.Cursor {
		t.Fatalf("cursors differ: %d %d", ra.Cursor, rb.Cursor)
	}
	// Another user sees nothing.
	h.now = h.now.Add(time.Minute)
	other := h.login("other@example.com")
	if _, ro := h.sync(other, 0); len(ro.Changes) != 0 || ro.Cursor != 0 {
		t.Fatalf("leak: %+v", ro)
	}
	// A cursor from the future asks the device to resync.
	if code, _ := h.sync(a, 999); code != 409 {
		t.Fatalf("future cursor: %d", code)
	}
}

func TestSyncClockAheadIsClamped(t *testing.T) {
	h := newHarness(t, nil)
	a := h.login("clock@example.com")
	_, r := h.sync(a, 0, ch("setting", "theme", `"dark"`, h.now.Add(48*time.Hour).UnixMilli()))
	if len(r.Changes) != 1 || r.Changes[0].UpdatedAt != h.now.Add(maxClockAhead).UnixMilli() {
		t.Fatalf("clamp: %+v", r)
	}
}

func TestSyncPagingAndQuota(t *testing.T) {
	h := newHarness(t, nil)
	h.s.cfg.MaxRecords = 5000
	a := h.login("page@example.com")
	h.now = h.now.Add(time.Minute)
	b := h.login("page@example.com")
	var batch []change
	for i := range 1000 {
		batch = append(batch, ch("review", fmt.Sprint(i), `{}`, 1))
	}
	h.sync(a, 0, batch...)
	batch = batch[:0]
	for i := 1000; i < 1500; i++ {
		batch = append(batch, ch("review", fmt.Sprint(i), `{}`, 1))
	}
	h.sync(a, 1000, batch...)

	var cursor int64
	seen := map[string]bool{}
	for pages := 0; ; pages++ {
		_, r := h.sync(b, cursor)
		for _, c := range r.Changes {
			seen[c.Key] = true
		}
		cursor = r.Cursor
		if !r.More {
			break
		}
		if pages > 3 {
			t.Fatal("paging does not end")
		}
	}
	if len(seen) != 1500 || cursor != 1500 {
		t.Fatalf("paged %d records, cursor %d", len(seen), cursor)
	}

	h.s.cfg.MaxRecords = 1500
	if code, _ := h.sync(a, cursor, ch("review", "new", `{}`, 1)); code != 413 {
		t.Fatalf("quota: %d", code)
	}
	if code, _ := h.sync(a, cursor, ch("review", "1", `{"x":1}`, 2)); code != 200 {
		t.Fatalf("update within quota: %d", code)
	}
}

func TestSyncRejectsBadInput(t *testing.T) {
	h := newHarness(t, nil)
	a := h.login("bad@example.com")
	for _, c := range []change{
		ch("Card", "k", `{}`, 1),
		ch("card", "", `{}`, 1),
		ch("card", "k", `{not json`, 1),
		ch("card", "k", `{}`, 0),
		ch("card", "k", `"`+strings.Repeat("x", maxValueBytes)+`"`, 1),
	} {
		if code, _ := h.sync(a, 0, c); code != 400 {
			t.Fatalf("%+v accepted: %d", c, code)
		}
	}
	if code, _ := h.sync("fl_nope", 0); code != 401 {
		t.Fatalf("bad token: %d", code)
	}
}

func TestSyncGzipAndDeleteAccount(t *testing.T) {
	h := newHarness(t, nil)
	a := h.login("zip@example.com")
	var buf bytes.Buffer
	zw := gzip.NewWriter(&buf)
	json.NewEncoder(zw).Encode(syncRequest{Changes: []change{ch("card", "k", `{"a":1}`, 1)}})
	zw.Close()
	r := httptest.NewRequest("POST", "/v1/sync", &buf)
	r.Header.Set("Authorization", "Bearer "+a)
	r.Header.Set("Content-Encoding", "gzip")
	w := httptest.NewRecorder()
	h.h.ServeHTTP(w, r)
	if w.Code != 200 {
		t.Fatalf("gzip sync: %d %s", w.Code, w.Body)
	}

	if code, _ := h.do("DELETE", "/v1/me", a, nil); code != 204 {
		t.Fatalf("delete: %d", code)
	}
	var n int
	h.s.db.QueryRow("SELECT count(*) FROM records").Scan(&n)
	if n != 0 {
		t.Fatalf("%d records left after deleting the account", n)
	}
	if code, _ := h.do("GET", "/v1/me", a, nil); code != 401 {
		t.Fatalf("session survives deletion: %d", code)
	}
}

func TestBackup(t *testing.T) {
	dir := t.TempDir()
	db, _ := openDB(filepath.Join(dir, "a.db"))
	db.Exec("INSERT INTO users (email, created_at) VALUES ('x@example.com', 1)")
	db.Close()
	if err := backup(filepath.Join(dir, "a.db"), filepath.Join(dir, "b.db")); err != nil {
		t.Fatal(err)
	}
	b, _ := openDB(filepath.Join(dir, "b.db"))
	defer b.Close()
	var n int
	b.QueryRow("SELECT count(*) FROM users").Scan(&n)
	if n != 1 {
		t.Fatalf("backup has %d users", n)
	}
}
