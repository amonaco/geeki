package api

import (
	"net/http"
	"regexp"
	"strings"
	"unicode/utf8"

	"geeki/internal/store"
)

var keyRE = regexp.MustCompile(`^[A-Z][A-Z0-9]{1,15}$`)

// reservedKeys are addresses of the app itself, which would hide a space or
// organization at the root.
var reservedKeys = map[string]bool{
	"ADMIN": true, "API": true, "ASSETS": true, "LOGIN": true, "ORGANIZATIONS": true, "PROFILE": true, "REGISTER": true, "SPACES": true, "USERS": true,
}

// cleanKey checks the key of a space or organization.
func cleanKey(key string, atRoot bool) (string, error) {
	key = strings.ToUpper(strings.TrimSpace(key))
	if !keyRE.MatchString(key) {
		return "", badRequest("the key must be 2-16 letters or digits, starting with a letter")
	}
	if atRoot && reservedKeys[key] {
		return "", badRequest("that key is used by Geeki itself, please choose another")
	}
	return key, nil
}

func cleanDetails(name, description *string) error {
	*name = strings.TrimSpace(*name)
	*description = strings.TrimSpace(*description)
	if *name == "" || utf8.RuneCountInString(*name) > 100 {
		return badRequest("the name must be 1-100 characters")
	}
	if utf8.RuneCountInString(*description) > 1000 {
		return badRequest("the description is limited to 1000 characters")
	}
	return nil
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
	orgID := int64(0)
	if key := r.PathValue("org"); key != "" {
		o, err := s.store.OrganizationByKey(r.Context(), key, u)
		if err != nil {
			return nil, err
		}
		orgID = o.ID
	}
	sp, err := s.store.SpaceByKey(r.Context(), orgID, r.PathValue("key"), u)
	if err != nil {
		return nil, err
	}
	return sp, authorize(sp, min)
}

func cleanSpace(sp *store.Space) error {
	if err := cleanDetails(&sp.Name, &sp.Description); err != nil {
		return err
	}
	switch sp.DefaultRole {
	case store.RoleNone, store.RoleViewer, store.RoleEditor:
		return nil
	}
	return badRequest("default role must be empty, 'viewer' or 'editor'")
}

// listSpaces lists every space the user can see, or those of one organization.
func (s *server) listSpaces(w http.ResponseWriter, r *http.Request, u *store.User) error {
	spaces, err := s.store.ListSpaces(r.Context(), u)
	if err != nil {
		return err
	}
	if key := r.PathValue("org"); key != "" {
		o, err := s.organization(r, u, key)
		if err != nil {
			return err
		}
		spaces = spacesIn(spaces, o)
	}
	return writeJSON(w, http.StatusOK, spaces)
}

// createSpace is for site administrators at the root, and for its own
// administrators in an organization.
func (s *server) createSpace(w http.ResponseWriter, r *http.Request, u *store.User) error {
	var org *store.OrgRef
	if key := r.PathValue("org"); key != "" {
		o, err := s.orgForAdmin(r, u)
		if err != nil {
			return err
		}
		org = o.Ref()
	} else if !u.IsAdmin {
		return errForbidden
	}
	var req struct {
		Key, Name, Description string
		DefaultRole            store.Role
	}
	if err := readJSON(r, &req); err != nil {
		return err
	}
	key, err := cleanKey(req.Key, org == nil)
	if err != nil {
		return err
	}
	sp := &store.Space{
		Key: key, Organization: org, Name: req.Name,
		Description: req.Description, DefaultRole: req.DefaultRole,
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
		Organization      *string // the key of the one to move to, or "" for the root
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
	if req.Organization != nil {
		if err := s.changeOrg(r, u, sp, *req.Organization); err != nil {
			return err
		}
	}
	if err := s.store.UpdateSpace(r.Context(), sp); err != nil {
		return err
	}
	return writeJSON(w, http.StatusOK, sp)
}

// changeOrg moves a space when it is saved. This changes who can see it, on both
// sides, so it is for site administrators.
func (s *server) changeOrg(r *http.Request, u *store.User, sp *store.Space, key string) error {
	if sp.Organization == nil && key == "" || sp.Organization != nil && strings.EqualFold(sp.Organization.Key, key) {
		return nil // it is already there
	}
	if !u.IsAdmin {
		return errForbidden
	}
	if sp.Owner != nil {
		return badRequest("personal spaces cannot be in an organization")
	}
	if key == "" {
		if reservedKeys[sp.Key] {
			return badRequest("that key is used by Geeki itself, so this space cannot be at the root")
		}
		sp.Organization = nil
		return nil
	}
	o, err := s.store.OrganizationByKey(r.Context(), key, u)
	if err != nil {
		return err
	}
	sp.Organization = o.Ref()
	return nil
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
