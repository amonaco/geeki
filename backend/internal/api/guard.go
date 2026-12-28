package api

import (
	"crypto/hmac"
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"encoding/binary"
	"fmt"
	"math"
	"net"
	"net/http"
	"net/netip"
	"strconv"
	"strings"
	"sync"
	"time"

	"geeki/internal/store"
)

// Protection against guessing passwords and mass sign-ups. The counts are kept
// in memory: restarting the API clears them, and each server has its own.
const (
	captchaAfter      = 3  // wrong passwords for one account before a sum is asked
	maxLoginFailures  = 10 // for one account
	maxAddrFailures   = 50 // from one network address, which an office may share
	loginWindow       = 15 * time.Minute
	maxAddrSignups    = 20
	signupWindow      = time.Hour
	captchaTTL        = 10 * time.Minute
	captchaNonceBytes = 16
)

type guard struct {
	accounts, addrs, signups, passwords *limiter
	captcha                             *captcha
}

func newGuard() *guard {
	return &guard{
		accounts:  newLimiter(maxLoginFailures, loginWindow),
		addrs:     newLimiter(maxAddrFailures, loginWindow),
		signups:   newLimiter(maxAddrSignups, signupWindow),
		passwords: newLimiter(maxLoginFailures, loginWindow),
		captcha:   newCaptcha(),
	}
}

// limiter allows max attempts for each key in a window of time, which starts
// at the first attempt.
type limiter struct {
	mu     sync.Mutex
	max    int
	window time.Duration
	now    func() time.Time
	hits   map[string]*hits
	sweep  time.Time // when to drop the windows that have ended
}

type hits struct {
	n    int
	ends time.Time
}

func newLimiter(max int, window time.Duration) *limiter {
	return &limiter{max: max, window: window, now: time.Now, hits: map[string]*hits{}}
}

// get returns the current window of a key, or nil. The caller holds the lock.
func (l *limiter) get(key string) *hits {
	h := l.hits[key]
	if h != nil && !l.now().Before(h.ends) {
		delete(l.hits, key)
		return nil
	}
	return h
}

// check returns the attempts used so far, and an error if none are left.
func (l *limiter) check(key string) (int, error) {
	l.mu.Lock()
	defer l.mu.Unlock()
	h := l.get(key)
	if h == nil {
		return 0, nil
	}
	return h.n, l.blocked(h)
}

func (l *limiter) blocked(h *hits) error {
	if h.n < l.max {
		return nil
	}
	return tooMany(h.ends.Sub(l.now()))
}

// take uses up one attempt and returns how many are used. Attempts are taken
// before the work they protect, so that many at once cannot slip through.
func (l *limiter) take(key string) (int, error) {
	l.mu.Lock()
	defer l.mu.Unlock()
	now := l.now()
	if now.After(l.sweep) {
		for k, h := range l.hits {
			if !now.Before(h.ends) {
				delete(l.hits, k)
			}
		}
		l.sweep = now.Add(l.window)
	}
	h := l.get(key)
	if h == nil {
		h = &hits{ends: now.Add(l.window)}
		l.hits[key] = h
	}
	if err := l.blocked(h); err != nil {
		return h.n, err
	}
	h.n++
	return h.n, nil
}

// giveBack returns one attempt that turned out to be legitimate.
func (l *limiter) giveBack(key string) {
	l.mu.Lock()
	defer l.mu.Unlock()
	if h := l.get(key); h != nil && h.n > 0 {
		h.n--
	}
}

func (l *limiter) reset(key string) {
	l.mu.Lock()
	defer l.mu.Unlock()
	delete(l.hits, key)
}

func tooMany(wait time.Duration) error {
	minutes := int(math.Ceil(wait.Minutes()))
	unit := "minutes"
	if minutes == 1 {
		unit = "minute"
	}
	return &httpError{
		status: http.StatusTooManyRequests,
		msg:    fmt.Sprintf("too many attempts. Try again in %d %s", minutes, unit),
		wait:   wait,
	}
}

// accountKey counts a user's name and email address as one account. Names that
// do not exist are counted too, so the limits do not reveal which ones do.
func accountKey(u *store.User, login string) string {
	if u != nil {
		return fmt.Sprintf("id:%d", u.ID)
	}
	return fmt.Sprintf("name:%x", sha256.Sum256([]byte(strings.ToLower(login))))
}

// clientAddr is the network address a request comes from. X-Forwarded-For can
// be made up by anyone, so it only counts when a proxy on this machine sends
// it, and then only the last entry, which is the one that proxy added.
func clientAddr(r *http.Request) string {
	host, _, err := net.SplitHostPort(r.RemoteAddr)
	if err != nil {
		return r.RemoteAddr
	}
	addr, err := netip.ParseAddr(host)
	if err != nil {
		return host
	}
	if addr.IsLoopback() {
		entries := strings.Split(strings.Join(r.Header.Values("X-Forwarded-For"), ","), ",")
		if a, err := netip.ParseAddr(strings.TrimSpace(entries[len(entries)-1])); err == nil {
			addr = a
		}
	}
	addr = addr.Unmap().WithZone("")
	if addr.Is6() { // one customer usually has a whole /64
		p, _ := addr.Prefix(64)
		return p.String()
	}
	return addr.String()
}

// captcha asks small sums. A question is not stored: its id is a random value
// and an expiry time, signed, and the numbers come from the same signature. Only
// the ids that were used are remembered, because each one works once.
type captcha struct {
	key  []byte
	now  func() time.Time
	mu   sync.Mutex
	used map[string]time.Time
}

type captchaAnswer struct {
	ID     string `json:"id"`
	Answer string `json:"answer"`
}

func newCaptcha() *captcha {
	key := make([]byte, 32)
	rand.Read(key)
	return &captcha{key: key, now: time.Now, used: map[string]time.Time{}}
}

// sign returns the half that goes in the id, and the secret half that picks
// the numbers.
func (c *captcha) sign(data []byte) (public, secret []byte) {
	m := hmac.New(sha256.New, c.key)
	m.Write(data)
	sum := m.Sum(nil)
	return sum[:16], sum[16:]
}

// sum picks a question such as (5 * 3) - 1. The answer is never below zero.
func sum(secret []byte) (question string, answer int) {
	a, b, c := int(secret[0]%8)+2, int(secret[1]%8)+2, int(secret[2]%4)+1
	first, second := "+", "+"
	answer = a + b
	if secret[3]%2 == 0 {
		first, answer = "*", a*b
	}
	if secret[4]%2 == 0 {
		second, c = "-", -c
	}
	answer += c
	return fmt.Sprintf("(%d %s %d) %s %d", a, first, b, second, max(c, -c)), answer
}

func (c *captcha) ask() (id, question string) {
	data := make([]byte, captchaNonceBytes, captchaNonceBytes+8)
	rand.Read(data)
	data = binary.BigEndian.AppendUint64(data, uint64(c.now().Add(captchaTTL).Unix()))
	public, secret := c.sign(data)
	question, _ = sum(secret)
	return base64.RawURLEncoding.EncodeToString(append(data, public...)), question
}

func captchaError(msg string) error {
	return &httpError{status: http.StatusBadRequest, msg: msg, captcha: true}
}

func (c *captcha) check(a captchaAnswer) error {
	if a.ID == "" || strings.TrimSpace(a.Answer) == "" {
		return captchaError("solve the sum to continue")
	}
	expired := captchaError("that sum has expired. Solve the new one")
	raw, err := base64.RawURLEncoding.Strict().DecodeString(a.ID)
	if err != nil || len(raw) != captchaNonceBytes+8+16 {
		return expired
	}
	data := raw[:captchaNonceBytes+8]
	public, secret := c.sign(data)
	if !hmac.Equal(public, raw[captchaNonceBytes+8:]) {
		return expired
	}
	now := c.now()
	ends := time.Unix(int64(binary.BigEndian.Uint64(data[captchaNonceBytes:])), 0)
	if !now.Before(ends) {
		return expired
	}

	// A wrong answer uses up the question too, or all answers could be tried.
	c.mu.Lock()
	for id, t := range c.used {
		if !now.Before(t) {
			delete(c.used, id)
		}
	}
	_, used := c.used[string(data)]
	c.used[string(data)] = ends
	c.mu.Unlock()
	if used {
		return expired
	}

	_, want := sum(secret)
	if got, err := strconv.Atoi(strings.TrimSpace(a.Answer)); err != nil || got != want {
		return captchaError("that is not the right answer. Solve the new sum")
	}
	return nil
}

func (s *server) getCaptcha(w http.ResponseWriter, _ *http.Request) error {
	id, question := s.guard.captcha.ask()
	return writeJSON(w, http.StatusOK, map[string]string{"id": id, "question": question})
}
