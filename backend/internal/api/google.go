package api

import (
	"context"
	"crypto/rand"
	"crypto/sha256"
	"crypto/subtle"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log"
	"net/http"
	"net/url"
	"strings"
	"time"

	"geeki/internal/store"
)

// Log in with Google: the OpenID Connect authorization code flow, with PKCE. It
// only lets in people who already have an account; it never creates one.

// Google holds the settings for logging in with Google, off if ClientID is empty.
type Google struct {
	ClientID     string
	ClientSecret string
	AuthURL      string // these two are Google's own unless a test sets them
	TokenURL     string
}

const (
	googleCookie = "geeki_google"
	googlePath   = "/api/auth/google"
)

var googleClient = &http.Client{Timeout: 10 * time.Second}

func (g *Google) setDefaults() {
	if g.AuthURL == "" {
		g.AuthURL = "https://accounts.google.com/o/oauth2/v2/auth"
	}
	if g.TokenURL == "" {
		g.TokenURL = "https://oauth2.googleapis.com/token"
	}
}

func (s *server) googleRedirectURI() string {
	return strings.TrimRight(s.cfg.PublicURL, "/") + googlePath + "/callback"
}

func (s *server) googleStart(w http.ResponseWriter, r *http.Request) error {
	if s.cfg.Google.ClientID == "" {
		return &httpError{status: http.StatusNotFound, msg: "logging in with Google is not set up"}
	}
	state, nonce, verifier := rand.Text(), rand.Text(), rand.Text()+rand.Text()
	back := base64.RawURLEncoding.EncodeToString([]byte(localPath(r.URL.Query().Get("redirect"))))
	s.setGoogleCookie(w, strings.Join([]string{state, nonce, verifier, back}, "."), 600)

	challenge := sha256.Sum256([]byte(verifier))
	q := url.Values{
		"client_id": {s.cfg.Google.ClientID}, "redirect_uri": {s.googleRedirectURI()}, "response_type": {"code"},
		"scope": {"openid email"}, "state": {state}, "nonce": {nonce}, "prompt": {"select_account"},
		"code_challenge": {base64.RawURLEncoding.EncodeToString(challenge[:])}, "code_challenge_method": {"S256"},
	}
	http.Redirect(w, r, s.cfg.Google.AuthURL+"?"+q.Encode(), http.StatusFound)
	return nil
}

// googleCallback is where Google sends the browser back. The answer is always a
// redirect, since a person is looking at it; the login screen explains errors.
func (s *server) googleCallback(w http.ResponseWriter, r *http.Request) error {
	s.setGoogleCookie(w, "", -1)
	fail := func(code string) error {
		http.Redirect(w, r, "/login?error="+code, http.StatusFound)
		return nil
	}
	c, err := r.Cookie(googleCookie)
	if err != nil || s.cfg.Google.ClientID == "" {
		return fail("google_failed")
	}
	// The cookie proves that this browser started the login.
	parts, q := strings.Split(c.Value, "."), r.URL.Query()
	if len(parts) != 4 || subtle.ConstantTimeCompare([]byte(parts[0]), []byte(q.Get("state"))) != 1 {
		return fail("google_failed")
	}
	if q.Get("error") != "" {
		return fail("google_cancelled")
	}
	claims, err := s.googleExchange(r.Context(), q.Get("code"), parts[2], parts[1])
	if err != nil {
		log.Printf("google login: %v", err)
		return fail("google_failed")
	}
	u, err := s.store.UserByGoogle(r.Context(), claims.Subject, claims.Email)
	if errors.Is(err, store.ErrNotFound) {
		return fail("google_no_account")
	}
	if err != nil {
		return err
	}
	if err := s.newSession(w, r, u); err != nil {
		return err
	}
	back, _ := base64.RawURLEncoding.DecodeString(parts[3])
	http.Redirect(w, r, localPath(string(back)), http.StatusFound)
	return nil
}

type googleClaims struct {
	Issuer        string `json:"iss"`
	Audience      string `json:"aud"`
	Expires       int64  `json:"exp"`
	Nonce         string `json:"nonce"`
	Subject       string `json:"sub"` // permanent, unlike the email address
	Email         string `json:"email"`
	EmailVerified bool   `json:"email_verified"`
}

// googleExchange trades the code for an ID token and checks it. The token comes
// straight from Google over TLS, so its signature does not need checking
// (OpenID Connect Core, 3.1.3.7).
func (s *server) googleExchange(ctx context.Context, code, verifier, nonce string) (*googleClaims, error) {
	form := url.Values{
		"grant_type": {"authorization_code"}, "code": {code}, "code_verifier": {verifier}, "redirect_uri": {s.googleRedirectURI()},
		"client_id": {s.cfg.Google.ClientID}, "client_secret": {s.cfg.Google.ClientSecret},
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, s.cfg.Google.TokenURL, strings.NewReader(form.Encode()))
	if err != nil {
		return nil, err
	}
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	res, err := googleClient.Do(req)
	if err != nil {
		return nil, err
	}
	defer res.Body.Close()
	var token struct {
		IDToken string `json:"id_token"`
		Error   string `json:"error"`
	}
	if err := json.NewDecoder(io.LimitReader(res.Body, 1<<20)).Decode(&token); err != nil {
		return nil, fmt.Errorf("token answer: %w", err)
	}
	if res.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("token request refused: %d %s", res.StatusCode, token.Error)
	}
	parts := strings.Split(token.IDToken, ".")
	if len(parts) != 3 {
		return nil, errors.New("no ID token in the answer")
	}
	raw, err := base64.RawURLEncoding.DecodeString(parts[1])
	if err != nil {
		return nil, err
	}
	var c googleClaims
	if err := json.Unmarshal(raw, &c); err != nil {
		return nil, err
	}
	switch {
	case c.Issuer != "https://accounts.google.com" && c.Issuer != "accounts.google.com":
		return nil, errors.New("wrong issuer")
	case c.Audience != s.cfg.Google.ClientID:
		return nil, errors.New("wrong audience")
	case c.Expires <= time.Now().Unix():
		return nil, errors.New("expired token")
	case c.Nonce != nonce:
		return nil, errors.New("wrong nonce")
	case c.Subject == "" || c.Email == "" || !c.EmailVerified:
		return nil, errors.New("no verified email address")
	}
	return &c, nil
}

func (s *server) setGoogleCookie(w http.ResponseWriter, value string, maxAge int) {
	http.SetCookie(w, &http.Cookie{
		Name: googleCookie, Value: value, Path: googlePath, MaxAge: maxAge,
		HttpOnly: true, Secure: s.cfg.SecureCookie, SameSite: http.SameSiteLaxMode,
	})
}

// localPath returns p if it is a path on this site, and the root otherwise, so
// that a login link can't send people to another site.
func localPath(p string) string {
	u, err := url.Parse(p)
	if err != nil || u.IsAbs() || u.Host != "" || !strings.HasPrefix(p, "/") || strings.HasPrefix(p, "//") || strings.ContainsAny(p, "\\\r\n\t") {
		return "/"
	}
	return p
}
