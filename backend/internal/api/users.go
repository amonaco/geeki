package api

import (
	"errors"
	"net/http"
	"net/mail"
	"regexp"
	"strings"
	"unicode/utf8"

	"golang.org/x/crypto/bcrypt"

	"geeki/internal/store"
)

var usernameRE = regexp.MustCompile(`^[a-z0-9](?:[a-z0-9._-]{0,30}[a-z0-9])$`)

// hashCost makes guessing slow. Only tests lower it.
var hashCost = bcrypt.DefaultCost

// dummyHash is compared against when a login names no user, so that response
// time does not reveal which accounts exist.
var dummyHash, _ = bcrypt.GenerateFromPassword([]byte("geeki"), bcrypt.DefaultCost)

type newUserRequest struct {
	Username    string `json:"username"`
	Email       string `json:"email"`
	DisplayName string `json:"displayName"`
	Password    string `json:"password"`
	IsAdmin     bool   `json:"isAdmin"` // honoured only on the admin endpoint
}

func (req *newUserRequest) toUser() (*store.User, error) {
	username, err := cleanUsername(req.Username)
	if err != nil {
		return nil, err
	}
	u := &store.User{Username: username, Email: req.Email, DisplayName: req.DisplayName}
	if err := cleanProfile(u); err != nil {
		return nil, err
	}
	hash, err := hashPassword(req.Password)
	u.PasswordHash = hash
	return u, err
}

func cleanUsername(name string) (string, error) {
	name = strings.ToLower(strings.TrimSpace(name))
	if !usernameRE.MatchString(name) {
		return "", badRequest("username must be 2-32 characters: letters, digits, '.', '_' or '-', starting and ending with a letter or digit")
	}
	return name, nil
}

func cleanProfile(u *store.User) error {
	u.Email = strings.TrimSpace(u.Email)
	u.DisplayName = strings.TrimSpace(u.DisplayName)
	u.JobTitle = strings.TrimSpace(u.JobTitle)
	u.Bio = strings.TrimSpace(u.Bio)
	if addr, err := mail.ParseAddress(u.Email); err != nil || addr.Address != u.Email || len(u.Email) > 254 {
		return badRequest("enter a valid email address")
	}
	if u.DisplayName == "" || utf8.RuneCountInString(u.DisplayName) > 80 {
		return badRequest("display name must be 1-80 characters")
	}
	if utf8.RuneCountInString(u.JobTitle) > 100 || utf8.RuneCountInString(u.Bio) > 2000 {
		return badRequest("job title is limited to 100 characters and bio to 2000")
	}
	return nil
}

func checkPassword(pw string) error {
	if utf8.RuneCountInString(pw) < 8 {
		return badRequest("password must be at least 8 characters")
	}
	if len(pw) > 72 { // bcrypt's limit
		return badRequest("password must be at most 72 bytes")
	}
	return nil
}

func hashPassword(pw string) (string, error) {
	if err := checkPassword(pw); err != nil {
		return "", err
	}
	h, err := bcrypt.GenerateFromPassword([]byte(pw), hashCost)
	return string(h), err
}

func (s *server) getConfig(w http.ResponseWriter, r *http.Request) error {
	hasUsers, err := s.store.HasUsers(r.Context())
	if err != nil {
		return err
	}
	return writeJSON(w, http.StatusOK, map[string]bool{
		"signupEnabled": s.cfg.SignupEnabled || !hasUsers,
		"firstRun":      !hasUsers,
		"googleLogin":   s.cfg.Google.ClientID != "",
	})
}

func (s *server) newSession(w http.ResponseWriter, r *http.Request, u *store.User) error {
	token, err := s.store.CreateSession(r.Context(), u.ID, sessionTTL)
	if err != nil {
		return err
	}
	s.setCookie(w, token, int(sessionTTL.Seconds()))
	return nil
}

func (s *server) startSession(w http.ResponseWriter, r *http.Request, u *store.User, status int) error {
	if err := s.newSession(w, r, u); err != nil {
		return err
	}
	return writeJSON(w, status, u)
}

func (s *server) setCookie(w http.ResponseWriter, value string, maxAge int) {
	http.SetCookie(w, &http.Cookie{
		Name: cookieName, Value: value, Path: "/", MaxAge: maxAge,
		HttpOnly: true, Secure: s.cfg.SecureCookie, SameSite: http.SameSiteLaxMode,
	})
}

func (s *server) register(w http.ResponseWriter, r *http.Request) error {
	var req struct {
		newUserRequest
		Captcha captchaAnswer `json:"captcha"`
	}
	if err := readJSON(r, &req); err != nil {
		return err
	}
	hasUsers, err := s.store.HasUsers(r.Context())
	if err != nil {
		return err
	}
	if hasUsers { // nothing to protect while setting up Geeki
		if !s.cfg.SignupEnabled {
			return store.ErrSignupClosed
		}
		if err := s.guard.captcha.check(req.Captcha); err != nil {
			return err
		}
	}
	if _, err := s.guard.signups.take(clientAddr(r)); err != nil {
		return err
	}
	u, err := req.toUser()
	if err != nil {
		return err
	}
	if err := s.store.Register(r.Context(), u, s.cfg.SignupEnabled); err != nil {
		return err
	}
	return s.startSession(w, r, u, http.StatusCreated)
}

func (s *server) login(w http.ResponseWriter, r *http.Request) error {
	var req struct {
		Login, Password string
		Captcha         captchaAnswer
	}
	if err := readJSON(r, &req); err != nil {
		return err
	}
	login := strings.TrimSpace(req.Login)
	u, err := s.store.UserByLogin(r.Context(), login)
	hash := dummyHash
	if err == nil {
		hash = []byte(u.PasswordHash)
	} else if !errors.Is(err, store.ErrNotFound) {
		return err
	}

	account, addr := accountKey(u, login), clientAddr(r)
	if _, err := s.guard.addrs.check(addr); err != nil {
		return err
	}
	failures, err := s.guard.accounts.check(account)
	if err != nil {
		return err
	}
	if failures >= captchaAfter {
		if err := s.guard.captcha.check(req.Captcha); err != nil {
			return err
		}
	}
	if _, err := s.guard.addrs.take(addr); err != nil {
		return err
	}
	if failures, err = s.guard.accounts.take(account); err != nil {
		return err
	}

	match := bcrypt.CompareHashAndPassword(hash, []byte(req.Password)) == nil
	if u == nil || !match || !u.IsActive {
		return &httpError{status: http.StatusUnauthorized, msg: "wrong username or password", captcha: failures >= captchaAfter}
	}
	s.guard.accounts.reset(account)
	s.guard.addrs.giveBack(addr)
	return s.startSession(w, r, u, http.StatusOK)
}

func (s *server) logout(w http.ResponseWriter, r *http.Request) error {
	if c, err := r.Cookie(cookieName); err == nil {
		if err := s.store.DeleteSession(r.Context(), c.Value); err != nil {
			return err
		}
	}
	s.setCookie(w, "", -1)
	w.WriteHeader(http.StatusNoContent)
	return nil
}

func (s *server) getMe(w http.ResponseWriter, _ *http.Request, u *store.User) error {
	return writeJSON(w, http.StatusOK, u)
}

func (s *server) updateMe(w http.ResponseWriter, r *http.Request, u *store.User) error {
	var req struct{ DisplayName, Email, JobTitle, Bio *string }
	if err := readJSON(r, &req); err != nil {
		return err
	}
	set(&u.DisplayName, req.DisplayName)
	set(&u.Email, req.Email)
	set(&u.JobTitle, req.JobTitle)
	set(&u.Bio, req.Bio)
	if err := cleanProfile(u); err != nil {
		return err
	}
	if err := s.store.UpdateProfile(r.Context(), u); err != nil {
		return err
	}
	return writeJSON(w, http.StatusOK, u)
}

// set overwrites dst when the request included the field.
func set[T any](dst, src *T) {
	if src != nil {
		*dst = *src
	}
}

func (s *server) changePassword(w http.ResponseWriter, r *http.Request, u *store.User) error {
	var req struct{ CurrentPassword, NewPassword string }
	if err := readJSON(r, &req); err != nil {
		return err
	}
	account := accountKey(u, "")
	if _, err := s.guard.passwords.take(account); err != nil {
		return err
	}
	if bcrypt.CompareHashAndPassword([]byte(u.PasswordHash), []byte(req.CurrentPassword)) != nil {
		return badRequest("current password is wrong")
	}
	s.guard.passwords.reset(account)
	hash, err := hashPassword(req.NewPassword)
	if err != nil {
		return err
	}
	c, err := r.Cookie(cookieName)
	if err != nil {
		return err
	}
	if err := s.store.SetPassword(r.Context(), u.ID, hash, c.Value); err != nil {
		return err
	}
	w.WriteHeader(http.StatusNoContent)
	return nil
}

func (s *server) searchUsers(w http.ResponseWriter, r *http.Request, _ *store.User) error {
	users, err := s.store.SearchUsers(r.Context(), strings.TrimSpace(r.URL.Query().Get("q")))
	if err != nil {
		return err
	}
	return writeJSON(w, http.StatusOK, users)
}

// getUser is the public profile: it leaves out the email address.
func (s *server) getUser(w http.ResponseWriter, r *http.Request, _ *store.User) error {
	u, err := s.store.UserByUsername(r.Context(), r.PathValue("username"))
	if err != nil {
		return err
	}
	return writeJSON(w, http.StatusOK, map[string]any{
		"id": u.ID, "username": u.Username, "displayName": u.DisplayName,
		"jobTitle": u.JobTitle, "bio": u.Bio, "createdAt": u.CreatedAt,
		"kaizenments": u.Kaizenments, "kaizepted": u.Kaizepted,
	})
}

func (s *server) adminListUsers(w http.ResponseWriter, r *http.Request, _ *store.User) error {
	users, err := s.store.ListUsers(r.Context())
	if err != nil {
		return err
	}
	return writeJSON(w, http.StatusOK, users)
}

func (s *server) adminCreateUser(w http.ResponseWriter, r *http.Request, _ *store.User) error {
	var req newUserRequest
	if err := readJSON(r, &req); err != nil {
		return err
	}
	u, err := req.toUser()
	if err != nil {
		return err
	}
	u.IsAdmin = req.IsAdmin
	if err := s.store.CreateUser(r.Context(), u); err != nil {
		return err
	}
	return writeJSON(w, http.StatusCreated, u)
}

func (s *server) adminGetUser(w http.ResponseWriter, r *http.Request, _ *store.User) error {
	id, err := pathID(r, "id")
	if err != nil {
		return err
	}
	u, err := s.store.UserByID(r.Context(), id)
	if err != nil {
		return err
	}
	return writeJSON(w, http.StatusOK, u)
}

func (s *server) adminUpdateUser(w http.ResponseWriter, r *http.Request, admin *store.User) error {
	id, err := pathID(r, "id")
	if err != nil {
		return err
	}
	var req struct {
		Username, Email, DisplayName, JobTitle, Bio, Password *string
		IsAdmin, IsActive                                     *bool
	}
	if err := readJSON(r, &req); err != nil {
		return err
	}
	var hash *string
	if req.Password != nil {
		if id == admin.ID {
			return badRequest("change your own password from your profile, which asks for the current one")
		}
		h, err := hashPassword(*req.Password)
		if err != nil {
			return err
		}
		hash = &h
	}
	u, err := s.store.UpdateUser(r.Context(), id, func(u *store.User) error {
		set(&u.Email, req.Email)
		set(&u.DisplayName, req.DisplayName)
		set(&u.JobTitle, req.JobTitle)
		set(&u.Bio, req.Bio)
		set(&u.PasswordHash, hash)
		set(&u.IsAdmin, req.IsAdmin)
		set(&u.IsActive, req.IsActive)
		if req.Username != nil {
			if u.Username, err = cleanUsername(*req.Username); err != nil {
				return err
			}
		}
		return cleanProfile(u)
	})
	if err != nil {
		return err
	}
	return writeJSON(w, http.StatusOK, u)
}
