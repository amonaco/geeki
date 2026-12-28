package api

import (
	"encoding/base64"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"testing"
	"time"
)

func TestGoogleLogin(t *testing.T) {
	// Stands in for Google's token endpoint and answers with these claims.
	var claims obj
	var sent url.Values
	google := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		r.ParseForm()
		sent = r.PostForm
		raw, _ := json.Marshal(claims)
		json.NewEncoder(w).Encode(obj{"id_token": "x." + base64.RawURLEncoding.EncodeToString(raw) + ".x"})
	}))
	defer google.Close()
	newClient := newServer(t, Config{SignupEnabled: true, PublicURL: "https://geeki.example.com/",
		Google: Google{ClientID: "id", ClientSecret: "secret", TokenURL: google.URL}})
	admin, bob := newClient(), newClient()
	admin.signup("root")
	bobPath := fmt.Sprintf("/api/admin/users/%v", bob.signup("bob")["id"])

	get := func(c *client, path string) *url.URL {
		t.Helper()
		c.http.CheckRedirect = func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }
		res, err := c.http.Get(c.base + path)
		if err != nil {
			t.Fatal(err)
		}
		res.Body.Close()
		to, err := res.Location()
		if err != nil {
			t.Fatalf("%s: %d, no redirect", path, res.StatusCode)
		}
		return to
	}
	// try logs a new browser in as a Google user, and says where it ends up.
	try := func(sub, email, back string, change obj) (*client, string) {
		t.Helper()
		c := newClient()
		q := get(c, "/api/auth/google?redirect="+url.QueryEscape(back)).Query()
		if q.Get("redirect_uri") != "https://geeki.example.com/api/auth/google/callback" || q.Get("code_challenge") == "" {
			t.Fatalf("sent to Google with %v", q)
		}
		claims = obj{"iss": "https://accounts.google.com", "aud": "id", "exp": time.Now().Unix() + 60,
			"nonce": q.Get("nonce"), "sub": sub, "email": email, "email_verified": true}
		for k, v := range change {
			claims[k] = v
		}
		return c, get(c, "/api/auth/google/callback?code=abc&state="+q.Get("state")).RequestURI()
	}
	want := func(got, want string) {
		t.Helper()
		if got != want {
			t.Fatalf("sent to %s, want %s", got, want)
		}
	}

	c, to := try("g1", "BOB@example.com", "/~bob?action=history", nil)
	want(to, "/~bob?action=history")
	if u := c.do("GET", "/api/me", nil, 200); u["username"] != "bob" {
		t.Fatalf("logged in as %v", u)
	}
	if sent.Get("code") != "abc" || sent.Get("client_secret") != "secret" || sent.Get("code_verifier") == "" {
		t.Fatalf("sent %v", sent)
	}

	// No account is made, and forged or unverified answers are refused.
	c, to = try("g2", "stranger@example.com", "/", nil)
	want(to, "/login?error=google_no_account")
	c.do("GET", "/api/me", nil, 401)
	for _, bad := range []obj{{"email_verified": false}, {"aud": "other"}, {"iss": "https://evil.example"}, {"nonce": "x"}, {"exp": 1}} {
		_, to = try("g1", "bob@example.com", "/", bad)
		want(to, "/login?error=google_failed")
	}
	c = newClient()
	want(get(c, "/api/auth/google/callback?code=abc&state=x").RequestURI(), "/login?error=google_failed") // never started
	get(c, "/api/auth/google")
	want(get(c, "/api/auth/google/callback?code=abc&state=x").RequestURI(), "/login?error=google_failed")
	for _, evil := range []string{"https://evil.example", "//evil.example", "/\\evil.example", "evil"} {
		_, to = try("g1", "bob@example.com", evil, nil)
		want(to, "/")
	}

	// The Google ID counts from now on, not the address.
	_, to = try("g1", "renamed@example.com", "/", nil)
	want(to, "/")
	_, to = try("g3", "bob@example.com", "/", nil)
	want(to, "/login?error=google_no_account")
	// A new password unties it, and a deactivated user stays out.
	admin.do("PATCH", bobPath, obj{"password": "new-password"}, 200)
	_, to = try("g1", "renamed@example.com", "/", nil)
	want(to, "/login?error=google_no_account")
	_, to = try("g3", "bob@example.com", "/", nil)
	want(to, "/")
	admin.do("PATCH", bobPath, obj{"isActive": false}, 200)
	_, to = try("g3", "bob@example.com", "/", nil)
	want(to, "/login?error=google_no_account")

	off := newServer(t, Config{})()
	off.do("GET", "/api/auth/google", nil, 404)
	if !strings.Contains(string(off.raw("GET", "/api/config", nil, 200)), `"googleLogin":false`) {
		t.Fatal("Google login should be off without a client ID")
	}
}
