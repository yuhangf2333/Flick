package main

import (
	"context"
	"crypto"
	"crypto/rsa"
	"crypto/sha256"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"math/big"
	"net/http"
	"slices"
	"strconv"
	"strings"
	"sync"
	"time"
)

const googleCertsURL = "https://www.googleapis.com/oauth2/v3/certs"

type googleClaims struct {
	Issuer        string          `json:"iss"`
	Audience      string          `json:"aud"`
	Subject       string          `json:"sub"`
	Email         string          `json:"email"`
	EmailVerified json.RawMessage `json:"email_verified"` // bool, or "true" in older tokens
	Expires       int64           `json:"exp"`
	IssuedAt      int64           `json:"iat"`
}

type verifiedGoogle struct {
	Subject       string
	Email         string
	EmailVerified bool
}

type tokenVerifier interface {
	verify(ctx context.Context, idToken string) (verifiedGoogle, error)
}

// googleVerifier checks Google ID tokens locally against Google's published
// keys, so a login costs one cached key fetch at most.
type googleVerifier struct {
	clients []string
	http    *http.Client
	now     func() time.Time

	certsURL string

	mu      sync.Mutex
	keys    map[string]*rsa.PublicKey
	fetched time.Time
	expires time.Time
}

func newGoogleVerifier(clients []string) *googleVerifier {
	return &googleVerifier{clients: clients, http: &http.Client{Timeout: 10 * time.Second}, now: time.Now, certsURL: googleCertsURL}
}

func (g *googleVerifier) verify(ctx context.Context, token string) (verifiedGoogle, error) {
	if len(g.clients) == 0 {
		return verifiedGoogle{}, errors.New("google login is not configured")
	}
	parts := strings.Split(token, ".")
	if len(parts) != 3 || len(token) > 4096 {
		return verifiedGoogle{}, errors.New("malformed token")
	}
	var header struct {
		Alg string `json:"alg"`
		Kid string `json:"kid"`
	}
	if err := decodeSegment(parts[0], &header); err != nil {
		return verifiedGoogle{}, err
	}
	if header.Alg != "RS256" {
		return verifiedGoogle{}, fmt.Errorf("unexpected alg %q", header.Alg)
	}
	key, err := g.key(ctx, header.Kid)
	if err != nil {
		return verifiedGoogle{}, err
	}
	sig, err := base64.RawURLEncoding.DecodeString(parts[2])
	if err != nil {
		return verifiedGoogle{}, err
	}
	digest := sha256.Sum256([]byte(parts[0] + "." + parts[1]))
	if err := rsa.VerifyPKCS1v15(key, crypto.SHA256, digest[:], sig); err != nil {
		return verifiedGoogle{}, err
	}
	var c googleClaims
	if err := decodeSegment(parts[1], &c); err != nil {
		return verifiedGoogle{}, err
	}
	now := g.now().Unix()
	switch {
	case c.Issuer != "accounts.google.com" && c.Issuer != "https://accounts.google.com":
		return verifiedGoogle{}, errors.New("wrong issuer")
	case !slices.Contains(g.clients, c.Audience):
		return verifiedGoogle{}, errors.New("wrong audience")
	case c.Expires < now-60 || c.IssuedAt > now+300:
		return verifiedGoogle{}, errors.New("expired")
	case c.Subject == "":
		return verifiedGoogle{}, errors.New("no subject")
	}
	verified := string(c.EmailVerified) == "true" || string(c.EmailVerified) == `"true"`
	return verifiedGoogle{Subject: c.Subject, Email: c.Email, EmailVerified: verified}, nil
}

func decodeSegment(seg string, v any) error {
	b, err := base64.RawURLEncoding.DecodeString(seg)
	if err != nil {
		return err
	}
	return json.Unmarshal(b, v)
}

func (g *googleVerifier) key(ctx context.Context, kid string) (*rsa.PublicKey, error) {
	g.mu.Lock()
	defer g.mu.Unlock()
	now := g.now()
	fresh := now.Before(g.expires)
	if k := g.keys[kid]; k != nil && fresh {
		return k, nil
	}
	// An unknown key id refetches at most once a minute, so forged tokens
	// cannot make us hammer Google.
	if fresh && now.Sub(g.fetched) < time.Minute {
		return nil, errors.New("unknown key id")
	}
	keys, maxAge, err := g.fetch(ctx)
	if err != nil {
		return nil, err
	}
	g.keys, g.fetched, g.expires = keys, now, now.Add(maxAge)
	if k := keys[kid]; k != nil {
		return k, nil
	}
	return nil, errors.New("unknown key id")
}

func (g *googleVerifier) fetch(ctx context.Context) (map[string]*rsa.PublicKey, time.Duration, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, g.certsURL, nil)
	if err != nil {
		return nil, 0, err
	}
	resp, err := g.http.Do(req)
	if err != nil {
		return nil, 0, err
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return nil, 0, fmt.Errorf("google certs: %s", resp.Status)
	}
	var set struct {
		Keys []struct {
			Kid, Kty, Alg, N, E string
		} `json:"keys"`
	}
	if err := json.NewDecoder(io.LimitReader(resp.Body, 1<<20)).Decode(&set); err != nil {
		return nil, 0, err
	}
	keys := map[string]*rsa.PublicKey{}
	for _, k := range set.Keys {
		if k.Kty != "RSA" {
			continue
		}
		n, err1 := base64.RawURLEncoding.DecodeString(k.N)
		e, err2 := base64.RawURLEncoding.DecodeString(k.E)
		if err1 != nil || err2 != nil || len(e) > 4 {
			continue
		}
		keys[k.Kid] = &rsa.PublicKey{N: new(big.Int).SetBytes(n), E: int(new(big.Int).SetBytes(e).Int64())}
	}
	if len(keys) == 0 {
		return nil, 0, errors.New("google certs: no keys")
	}
	return keys, cacheMaxAge(resp.Header.Get("Cache-Control")), nil
}

func cacheMaxAge(h string) time.Duration {
	for _, part := range strings.Split(h, ",") {
		if v, ok := strings.CutPrefix(strings.TrimSpace(part), "max-age="); ok {
			if n, err := strconv.Atoi(v); err == nil && n > 0 {
				return min(time.Duration(n)*time.Second, 24*time.Hour)
			}
		}
	}
	return time.Hour
}
