package api

import (
	"net/http"

	"geeki/internal/store"
)

// organization loads one that the user can see: as a member, or as a guest who
// has access to a space in it. Others are told that it does not exist.
func (s *server) organization(r *http.Request, u *store.User, key string) (*store.Organization, error) {
	o, err := s.store.OrganizationByKey(r.Context(), key, u)
	if err != nil || o.Role != store.OrgNone {
		return o, err
	}
	spaces, err := s.store.ListSpaces(r.Context(), u)
	if err != nil {
		return nil, err
	}
	if len(spacesIn(spaces, o)) == 0 {
		return nil, store.ErrNotFound
	}
	o.Role = store.OrgGuest
	return o, nil
}

func (s *server) orgForAdmin(r *http.Request, u *store.User) (*store.Organization, error) {
	o, err := s.organization(r, u, r.PathValue("org"))
	if err == nil && o.Role != store.OrgAdmin {
		err = errForbidden
	}
	return o, err
}

func spacesIn(spaces []*store.Space, o *store.Organization) []*store.Space {
	out := []*store.Space{}
	for _, sp := range spaces {
		if sp.Organization != nil && sp.Organization.ID == o.ID {
			out = append(out, sp)
		}
	}
	return out
}

func (s *server) listOrganizations(w http.ResponseWriter, r *http.Request, u *store.User) error {
	spaces, err := s.store.ListSpaces(r.Context(), u)
	if err != nil {
		return err
	}
	orgs, err := s.store.ListOrganizations(r.Context(), u, spaces)
	if err != nil {
		return err
	}
	return writeJSON(w, http.StatusOK, orgs)
}

func (s *server) createOrganization(w http.ResponseWriter, r *http.Request, u *store.User) error {
	var req struct{ Key, Name, Description string }
	if err := readJSON(r, &req); err != nil {
		return err
	}
	key, err := cleanKey(req.Key, true)
	if err != nil {
		return err
	}
	o := &store.Organization{Key: key, Name: req.Name, Description: req.Description}
	if err := cleanDetails(&o.Name, &o.Description); err != nil {
		return err
	}
	if err := s.store.CreateOrganization(r.Context(), o, u.ID); err != nil {
		return err
	}
	return writeJSON(w, http.StatusCreated, o)
}

func (s *server) getOrganization(w http.ResponseWriter, r *http.Request, u *store.User) error {
	o, err := s.organization(r, u, r.PathValue("org"))
	if err != nil {
		return err
	}
	return writeJSON(w, http.StatusOK, o)
}

func (s *server) updateOrganization(w http.ResponseWriter, r *http.Request, u *store.User) error {
	o, err := s.orgForAdmin(r, u)
	if err != nil {
		return err
	}
	var req struct{ Name, Description *string }
	if err := readJSON(r, &req); err != nil {
		return err
	}
	set(&o.Name, req.Name)
	set(&o.Description, req.Description)
	if err := cleanDetails(&o.Name, &o.Description); err != nil {
		return err
	}
	if err := s.store.UpdateOrganization(r.Context(), o); err != nil {
		return err
	}
	return writeJSON(w, http.StatusOK, o)
}

func (s *server) deleteOrganization(w http.ResponseWriter, r *http.Request, u *store.User) error {
	o, err := s.orgForAdmin(r, u)
	if err != nil {
		return err
	}
	if err := s.store.DeleteOrganization(r.Context(), o.ID); err != nil {
		return err
	}
	w.WriteHeader(http.StatusNoContent)
	return nil
}

func (s *server) listMembers(w http.ResponseWriter, r *http.Request, u *store.User) error {
	o, err := s.orgForAdmin(r, u)
	if err != nil {
		return err
	}
	members, err := s.store.ListMembers(r.Context(), o.ID)
	if err != nil {
		return err
	}
	return writeJSON(w, http.StatusOK, members)
}

func (s *server) setMember(w http.ResponseWriter, r *http.Request, u *store.User) error {
	o, err := s.orgForAdmin(r, u)
	if err != nil {
		return err
	}
	userID, err := pathID(r, "userID")
	if err != nil {
		return err
	}
	var req struct{ Role store.OrgRole }
	if err := readJSON(r, &req); err != nil {
		return err
	}
	if req.Role != store.OrgMember && req.Role != store.OrgAdmin {
		return badRequest("role must be 'member' or 'admin'")
	}
	if err := s.store.SetMember(r.Context(), o.ID, userID, req.Role); err != nil {
		return err
	}
	w.WriteHeader(http.StatusNoContent)
	return nil
}

func (s *server) removeMember(w http.ResponseWriter, r *http.Request, u *store.User) error {
	o, err := s.orgForAdmin(r, u)
	if err != nil {
		return err
	}
	userID, err := pathID(r, "userID")
	if err != nil {
		return err
	}
	if err := s.store.RemoveMember(r.Context(), o.ID, userID); err != nil {
		return err
	}
	w.WriteHeader(http.StatusNoContent)
	return nil
}
