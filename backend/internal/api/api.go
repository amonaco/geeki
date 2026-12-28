// Package api exposes Geeki's JSON API over HTTP.
package api

import (
	"context"
	"encoding/json"
	"errors"
	"log"
	"net/http"
	"net/url"
	"strconv"
	"time"

	"geeki/internal/store"
)

const (
	cookieName  = "geeki_session"
	sessionTTL  = 7 * 24 * time.Hour
	maxBodySize = 2 << 20
)

type Config struct {
	SignupEnabled bool
	SecureCookie  bool   // set when served over HTTPS
	PublicURL     string // where people open Geeki, needed for Google
	Google        Google
}

type server struct {
	store *store.Store
	cfg   Config
	guard *guard
}

// httpError is an error whose message is safe to show to the client.
type httpError struct {
	status  int
	msg     string
	wait    time.Duration // when to try again, for 429
	captcha bool          // the next try has to come with a solved sum
}

func (e *httpError) Error() string { return e.msg }

func badRequest(msg string) error { return &httpError{status: http.StatusBadRequest, msg: msg} }

var (
	errForbidden = &httpError{status: http.StatusForbidden, msg: "you do not have permission to do that"}
	errNoSession = &httpError{status: http.StatusUnauthorized, msg: "please sign in"}
)

type handler func(w http.ResponseWriter, r *http.Request) error
type userHandler func(w http.ResponseWriter, r *http.Request, u *store.User) error

func New(st *store.Store, cfg Config) http.Handler {
	cfg.Google.setDefaults()
	s := &server{st, cfg, newGuard()}
	mux := http.NewServeMux()

	public := func(pattern string, h handler) { mux.HandleFunc(pattern, s.wrap(h)) }
	user := func(pattern string, h userHandler) { public(pattern, s.requireUser(h)) }
	admin := func(pattern string, h userHandler) {
		user(pattern, func(w http.ResponseWriter, r *http.Request, u *store.User) error {
			if !u.IsAdmin {
				return errForbidden
			}
			return h(w, r, u)
		})
	}

	public("GET /api/config", s.getConfig)
	public("GET /api/auth/captcha", s.getCaptcha)
	public("POST /api/auth/register", s.register)
	public("POST /api/auth/login", s.login)
	public("POST /api/auth/logout", s.logout)
	public("GET /api/auth/google", s.googleStart)
	public("GET /api/auth/google/callback", s.googleCallback)

	user("GET /api/me", s.getMe)
	user("PATCH /api/me", s.updateMe)
	user("POST /api/me/password", s.changePassword)
	user("GET /api/users", s.searchUsers)
	user("GET /api/users/{username}", s.getUser)

	admin("GET /api/admin/users", s.adminListUsers)
	admin("POST /api/admin/users", s.adminCreateUser)
	admin("POST /api/admin/users/import", s.adminImportUsers)
	admin("GET /api/admin/users/{id}", s.adminGetUser)
	admin("PATCH /api/admin/users/{id}", s.adminUpdateUser)

	user("GET /api/organizations", s.listOrganizations)
	admin("POST /api/organizations", s.createOrganization)
	user("GET /api/organizations/{org}", s.getOrganization)
	user("PATCH /api/organizations/{org}", s.updateOrganization)
	admin("DELETE /api/organizations/{org}", s.deleteOrganization)
	user("GET /api/organizations/{org}/members", s.listMembers)
	user("PUT /api/organizations/{org}/members/{userID}", s.setMember)
	user("DELETE /api/organizations/{org}/members/{userID}", s.removeMember)

	// The same for spaces at the root and in an organization.
	for _, spaces := range []string{"/api/spaces", "/api/organizations/{org}/spaces"} {
		user("GET "+spaces, s.listSpaces)
		user("POST "+spaces, s.createSpace)
		user("GET "+spaces+"/{key}", s.getSpace)
		user("PATCH "+spaces+"/{key}", s.updateSpace)
		user("DELETE "+spaces+"/{key}", s.deleteSpace)
		user("GET "+spaces+"/{key}/permissions", s.listPermissions)
		user("PUT "+spaces+"/{key}/permissions/{userID}", s.setPermission)
		user("DELETE "+spaces+"/{key}/permissions/{userID}", s.removePermission)
	}

	// Everything is a node in one tree: / is the root, /ops a space, and
	// /ops/guides/deploying a page. In an organization they are /acme,
	// /acme/ops and /acme/ops/guides/deploying. Actions never appear in the path.
	user("GET /api/tree/{path...}", s.getNode) // ?recursive, ?history, ?version=N
	user("POST /api/tree/{path...}", s.createPage)
	user("PUT /api/tree/{path...}", s.updatePage)
	user("DELETE /api/tree/{path...}", s.deletePage)
	user("GET /api/pages/{id}", s.getPageByID) // permanent: survives renames and moves

	// Comments are found by the path of their page, and changed by number.
	user("GET /api/comments/{path...}", s.listComments) // ?kaizen
	user("POST /api/comments/{path...}", s.createComment)
	user("PATCH /api/comments/{id}", s.updateComment)
	user("DELETE /api/comments/{id}", s.deleteComment)

	// Kept distinct from "not found", which means a missing user, space or page.
	public("/api/", func(http.ResponseWriter, *http.Request) error {
		return &httpError{status: http.StatusNotFound, msg: "the running API does not have this feature. If Geeki was just updated, restart the API"}
	})
	return mux
}

func (s *server) wrap(h handler) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Cache-Control", "no-store")
		if !sameOrigin(r) {
			writeError(w, r, &httpError{status: http.StatusForbidden, msg: "cross-origin request rejected"})
			return
		}
		r.Body = http.MaxBytesReader(w, r.Body, maxBodySize)
		if err := h(w, r); err != nil {
			writeError(w, r, err)
		}
	}
}

// sameOrigin blocks cross-site writes (CSRF), on top of the SameSite cookie.
// Non-browser clients send neither header and are let through.
func sameOrigin(r *http.Request) bool {
	if r.Method == http.MethodGet || r.Method == http.MethodHead || r.Method == http.MethodOptions {
		return true
	}
	if site := r.Header.Get("Sec-Fetch-Site"); site != "" {
		return site == "same-origin" || site == "none"
	}
	origin := r.Header.Get("Origin")
	if origin == "" {
		return true
	}
	u, err := url.Parse(origin)
	return err == nil && u.Host == r.Host
}

func (s *server) requireUser(h userHandler) handler {
	return func(w http.ResponseWriter, r *http.Request) error {
		c, err := r.Cookie(cookieName)
		if err != nil {
			return errNoSession
		}
		u, err := s.store.UserBySession(r.Context(), c.Value)
		if errors.Is(err, store.ErrNotFound) {
			return errNoSession
		}
		if err != nil {
			return err
		}
		return h(w, r, u)
	}
}

func writeJSON(w http.ResponseWriter, status int, v any) error {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	return json.NewEncoder(w).Encode(v)
}

func writeError(w http.ResponseWriter, r *http.Request, err error) {
	status, msg := http.StatusInternalServerError, "internal error"
	body := map[string]any{}
	var he *httpError
	switch {
	case errors.As(err, &he):
		status, msg = he.status, he.msg
		if he.captcha {
			body["captchaRequired"] = true
		}
		if he.wait > 0 {
			w.Header().Set("Retry-After", strconv.Itoa(int(he.wait.Seconds())+1))
		}
	case errors.Is(err, store.ErrNotFound):
		status, msg = http.StatusNotFound, "not found"
	case errors.Is(err, store.ErrVersionConflict):
		status, msg = http.StatusConflict, "someone else changed this page while you were editing it"
	case errors.Is(err, store.ErrUsernameTaken), errors.Is(err, store.ErrEmailTaken),
		errors.Is(err, store.ErrKeyTaken), errors.Is(err, store.ErrTitleTaken), errors.Is(err, store.ErrLastAdmin), errors.Is(err, store.ErrOrgNotEmpty):
		status, msg = http.StatusConflict, err.Error()
	case errors.Is(err, store.ErrBadParent):
		status, msg = http.StatusBadRequest, err.Error()
	case errors.Is(err, store.ErrSignupClosed):
		status, msg = http.StatusForbidden, err.Error()
	case errors.Is(err, context.Canceled):
		return // the client went away
	default:
		log.Printf("%s %s: %v", r.Method, r.URL.Path, err)
	}
	body["error"] = msg
	writeJSON(w, status, body)
}

func readJSON(r *http.Request, v any) error {
	if err := json.NewDecoder(r.Body).Decode(v); err != nil {
		var tooBig *http.MaxBytesError
		if errors.As(err, &tooBig) {
			return &httpError{status: http.StatusRequestEntityTooLarge, msg: "that is too large to save"}
		}
		return badRequest("invalid JSON body")
	}
	return nil
}

func pathID(r *http.Request, name string) (int64, error) {
	id, err := strconv.ParseInt(r.PathValue(name), 10, 64)
	if err != nil {
		return 0, store.ErrNotFound
	}
	return id, nil
}
