package api

import (
	"net/http"
	"regexp"
	"strings"
	"unicode/utf8"

	"geeki/internal/store"
)

var spaceKeyRE = regexp.MustCompile(`^[A-Z][A-Z0-9]{1,15}$`)

// reservedKeys are addresses of the app itself, which a space would be hidden by.
var reservedKeys = map[string]bool{
	"ADMIN": true, "API": true, "ASSETS": true, "LOGIN": true, "PROFILE": true, "REGISTER": true, "SPACES": true, "USERS": true,
}

// authorize checks u's role in a space. Spaces the user cannot see at all are
// reported as missing, so their existence is not revealed.
func authorize(sp *store.Space, min store.Role) error {
	if sp.Role == store.RoleNone {
		return store.ErrNotFound
	}
	if !sp.Role.AtLeast(min) {
		return errForbidden
	}
	return nil
}

// space loads the space named in the URL and checks the user's role in it.
func (s *server) space(r *http.Request, u *store.User, min store.Role) (*store.Space, error) {
	sp, err := s.store.SpaceByKey(r.Context(), r.PathValue("key"), u)
	if err != nil {
		return nil, err
	}
	return sp, authorize(sp, min)
}

func cleanSpace(sp *store.Space) error {
	sp.Name = strings.TrimSpace(sp.Name)
	sp.Description = strings.TrimSpace(sp.Description)
	if sp.Name == "" || utf8.RuneCountInString(sp.Name) > 100 {
		return badRequest("space name must be 1-100 characters")
	}
	if utf8.RuneCountInString(sp.Description) > 1000 {
		return badRequest("description is limited to 1000 characters")
	}
	switch sp.DefaultRole {
	case store.RoleNone, store.RoleViewer, store.RoleEditor:
		return nil
	}
	return badRequest("default role must be empty, 'viewer' or 'editor'")
}

func (s *server) listSpaces(w http.ResponseWriter, r *http.Request, u *store.User) error {
	spaces, err := s.store.ListSpaces(r.Context(), u)
	if err != nil {
		return err
	}
	return writeJSON(w, http.StatusOK, spaces)
}

func (s *server) createSpace(w http.ResponseWriter, r *http.Request, u *store.User) error {
	var req struct {
		Key, Name, Description string
		DefaultRole            store.Role
	}
	if err := readJSON(r, &req); err != nil {
		return err
	}
	sp := &store.Space{
		Key: strings.ToUpper(strings.TrimSpace(req.Key)), Name: req.Name,
		Description: req.Description, DefaultRole: req.DefaultRole,
	}
	if !spaceKeyRE.MatchString(sp.Key) {
		return badRequest("space key must be 2-16 letters or digits, starting with a letter")
	}
	if reservedKeys[sp.Key] {
		return badRequest("that key is used by Geeki itself, please choose another")
	}
	if err := cleanSpace(sp); err != nil {
		return err
	}
	if err := s.store.CreateSpace(r.Context(), sp, u.ID); err != nil {
		return err
	}
	return writeJSON(w, http.StatusCreated, sp)
}

func (s *server) getSpace(w http.ResponseWriter, r *http.Request, u *store.User) error {
	sp, err := s.space(r, u, store.RoleViewer)
	if err != nil {
		return err
	}
	return writeJSON(w, http.StatusOK, sp)
}

func (s *server) updateSpace(w http.ResponseWriter, r *http.Request, u *store.User) error {
	sp, err := s.space(r, u, store.RoleAdmin)
	if err != nil {
		return err
	}
	var req struct {
		Name, Description *string
		DefaultRole       *store.Role
	}
	if err := readJSON(r, &req); err != nil {
		return err
	}
	set(&sp.Name, req.Name)
	set(&sp.Description, req.Description)
	set(&sp.DefaultRole, req.DefaultRole)
	if err := cleanSpace(sp); err != nil {
		return err
	}
	if err := s.store.UpdateSpace(r.Context(), sp); err != nil {
		return err
	}
	return writeJSON(w, http.StatusOK, sp)
}

func (s *server) deleteSpace(w http.ResponseWriter, r *http.Request, u *store.User) error {
	sp, err := s.space(r, u, store.RoleAdmin)
	if err != nil {
		return err
	}
	if sp.Owner != nil {
		return badRequest("personal spaces cannot be deleted")
	}
	if err := s.store.DeleteSpace(r.Context(), sp.ID); err != nil {
		return err
	}
	w.WriteHeader(http.StatusNoContent)
	return nil
}

func (s *server) listPermissions(w http.ResponseWriter, r *http.Request, u *store.User) error {
	sp, err := s.space(r, u, store.RoleAdmin)
	if err != nil {
		return err
	}
	perms, err := s.store.ListPermissions(r.Context(), sp.ID)
	if err != nil {
		return err
	}
	return writeJSON(w, http.StatusOK, perms)
}

func (s *server) setPermission(w http.ResponseWriter, r *http.Request, u *store.User) error {
	sp, err := s.space(r, u, store.RoleAdmin)
	if err != nil {
		return err
	}
	userID, err := pathID(r, "userID")
	if err != nil {
		return err
	}
	var req struct{ Role store.Role }
	if err := readJSON(r, &req); err != nil {
		return err
	}
	switch req.Role {
	case store.RoleViewer, store.RoleEditor, store.RoleAdmin:
	default:
		return badRequest("role must be 'viewer', 'editor' or 'admin'")
	}
	if sp.Owner != nil && sp.Owner.ID == userID {
		return badRequest("the owner always administers their personal space")
	}
	if err := s.store.SetPermission(r.Context(), sp.ID, userID, req.Role); err != nil {
		return err
	}
	w.WriteHeader(http.StatusNoContent)
	return nil
}

func (s *server) removePermission(w http.ResponseWriter, r *http.Request, u *store.User) error {
	sp, err := s.space(r, u, store.RoleAdmin)
	if err != nil {
		return err
	}
	userID, err := pathID(r, "userID")
	if err != nil {
		return err
	}
	if err := s.store.RemovePermission(r.Context(), sp.ID, userID); err != nil {
		return err
	}
	w.WriteHeader(http.StatusNoContent)
	return nil
}
