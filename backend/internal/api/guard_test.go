package api

import (
	"fmt"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"
	"time"
)

// captcha fetches a sum and solves it.
func (c *client) captcha() obj {
	c.t.Helper()
	q := c.do("GET", "/api/auth/captcha", nil, 200)
	return obj{"id": q["id"], "answer": fmt.Sprint(solve(c.t, q["question"].(string)))}
}

func solve(t *testing.T, question string) int {
	t.Helper()
	var a, b, c int
	var first, second string
	if _, err := fmt.Sscanf(question, "(%d %s %d) %s %d", &a, &first, &b, &second, &c); err != nil {
		t.Fatalf("question %q: %v", question, err)
	}
	n := a + b
	if first == "*" {
		n = a * b
	}
	if second == "-" {
		return n - c
	}
	return n + c
}

func TestSolve(t *testing.T) { // the other tests rely on it
	if n := solve(t, "(5 * 3) - 1"); n != 14 {
		t.Fatal(n)
	}
}

func TestLoginLimits(t *testing.T) {
	newClient := newServer(t, Config{SignupEnabled: true})
	newClient().signup("root")
	newClient().signup("bob")
	c := newClient()
	try := func(login, password string, captcha obj, want int) obj {
		t.Helper()
		return c.do("POST", "/api/auth/login", obj{"login": login, "password": password, "captcha": captcha}, want)
	}

	// The username and the email address count as the same account, and a name
	// that does not exist behaves the same.
	for _, names := range [][]string{{"bob", "BOB@example.com", "Bob"}, {"ghost", "GHOST", "ghost"}} {
		for i, name := range names {
			if got := try(name, "nope", nil, 401)["captchaRequired"] == true; got != (i == 2) {
				t.Fatalf("%s, attempt %d: captchaRequired is %v", name, i+1, got)
			}
		}
		if try(names[0], "nope", nil, 400)["captchaRequired"] != true {
			t.Fatal("the fourth attempt should need a sum")
		}
	}

	// Even the right password needs the sum now, and solving it starts afresh.
	try("bob", "password-bob", nil, 400)
	try("bob", "password-bob", c.captcha(), 200)
	try("bob", "nope", nil, 401)

	for range 9 {
		try("bob", "nope", c.captcha(), 401)
	}
	if msg := try("bob", "password-bob", c.captcha(), 429)["error"]; msg != "too many attempts. Try again in 15 minutes" {
		t.Fatal(msg)
	}
	try("root", "password-root", nil, 200) // others are not affected
}

func TestCurrentPasswordLimit(t *testing.T) {
	c := newServer(t, Config{})()
	c.signup("root")
	for range maxLoginFailures {
		c.do("POST", "/api/me/password", obj{"currentPassword": "nope", "newPassword": "new-password"}, 400)
	}
	c.do("POST", "/api/me/password", obj{"currentPassword": "password-root", "newPassword": "new-password"}, 429)
}

func TestSignupLimits(t *testing.T) {
	newClient := newServer(t, Config{SignupEnabled: true})
	c := newClient()
	person := func(name string, captcha obj) obj {
		return obj{"username": name, "email": name + "@example.com", "displayName": name, "password": "password1", "captcha": captcha}
	}
	c.do("POST", "/api/auth/register", person("root", nil), 201) // setting up needs no sum
	c.do("POST", "/api/auth/register", person("bob", nil), 400)
	c.do("POST", "/api/auth/register", person("bob", obj{"id": "made-up", "answer": "4"}), 400)

	solved := c.captcha()
	c.do("POST", "/api/auth/register", person("bob", solved), 201)
	c.do("POST", "/api/auth/register", person("cat", solved), 400) // works once

	wrong := c.captcha()
	right := wrong["answer"]
	wrong["answer"] = "999"
	c.do("POST", "/api/auth/register", person("cat", wrong), 400)
	wrong["answer"] = right // a wrong answer uses the sum up
	c.do("POST", "/api/auth/register", person("cat", wrong), 400)

	for i := range maxAddrSignups - 2 {
		c.do("POST", "/api/auth/register", person(fmt.Sprintf("user%d", i), c.captcha()), 201)
	}
	c.do("POST", "/api/auth/register", person("cat", c.captcha()), 429)
}

func TestLimiter(t *testing.T) {
	now := time.Unix(1000, 0)
	l := newLimiter(5, time.Minute)
	l.now = func() time.Time { return now }

	// Attempts made at the same moment cannot exceed the limit.
	var wg sync.WaitGroup
	var mu sync.Mutex
	allowed := 0
	for range 200 {
		wg.Add(1)
		go func() {
			defer wg.Done()
			if _, err := l.take("a"); err == nil {
				mu.Lock()
				allowed++
				mu.Unlock()
			}
		}()
	}
	wg.Wait()
	if allowed != 5 {
		t.Fatalf("allowed %d of 5", allowed)
	}
	if _, err := l.take("b"); err != nil {
		t.Fatal("keys must not affect each other")
	}
	now = now.Add(59 * time.Second)
	if _, err := l.check("a"); err == nil {
		t.Fatal("should still be blocked")
	}
	now = now.Add(2 * time.Second)
	if n, err := l.take("a"); n != 1 || err != nil {
		t.Fatalf("should start again: %d, %v", n, err)
	}
	if len(l.hits) != 1 {
		t.Fatalf("ended windows should be dropped, %d left", len(l.hits))
	}
}

func TestCaptcha(t *testing.T) {
	now := time.Unix(1000, 0)
	c := newCaptcha()
	c.now = func() time.Time { return now }
	kinds := map[string]bool{}
	for range 300 {
		id, q := c.ask()
		n := solve(t, q)
		if n < 0 || c.check(captchaAnswer{id, fmt.Sprintf(" %d ", n)}) != nil {
			t.Fatalf("%s = %d was refused", q, n)
		}
		f := strings.Fields(q)
		kinds[f[1]+f[3]] = true
	}
	if len(kinds) != 4 {
		t.Fatalf("kinds of sums: %v", kinds)
	}

	id, q := c.ask()
	now = now.Add(captchaTTL)
	if c.check(captchaAnswer{id, fmt.Sprint(solve(t, q))}) == nil {
		t.Fatal("an old sum must be refused")
	}
	if len(c.used) != 300 {
		t.Fatalf("used: %d", len(c.used))
	}
	id, q = c.ask()
	if err := c.check(captchaAnswer{id, fmt.Sprint(solve(t, q))}); err != nil || len(c.used) != 1 {
		t.Fatalf("old ids should be dropped: %v, %d left", err, len(c.used))
	}
}

func TestClientAddr(t *testing.T) {
	for _, tc := range []struct{ remote, forwarded, want string }{
		{"203.0.113.9:1234", "", "203.0.113.9"},
		{"203.0.113.9:1234", "198.51.100.1", "203.0.113.9"}, // made up by the client
		{"127.0.0.1:1234", "", "127.0.0.1"},
		{"127.0.0.1:1234", "198.51.100.1, 203.0.113.9", "203.0.113.9"},
		{"[::1]:1234", "::ffff:203.0.113.9", "203.0.113.9"},
		{"[2001:db8:1:2:3::4]:1234", "", "2001:db8:1:2::/64"},
		{"127.0.0.1:1234", "nonsense", "127.0.0.1"},
	} {
		r := httptest.NewRequest("GET", "/", nil)
		r.RemoteAddr = tc.remote
		if tc.forwarded != "" {
			r.Header.Set("X-Forwarded-For", tc.forwarded)
		}
		if got := clientAddr(r); got != tc.want {
			t.Errorf("%s, %q: got %s, want %s", tc.remote, tc.forwarded, got, tc.want)
		}
	}
}
