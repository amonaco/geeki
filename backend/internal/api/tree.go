package api

import (
	"errors"
	"net/http"
	"strconv"
	"strings"
	"unicode/utf8"

	"geeki/internal/store"
)

// Every node has a type, path, name, title and children; the others add
// their own details.
type rootNode struct {
	Type     string `json:"type"` // root
	Path     string `json:"path"`
	Name     string `json:"name"`
	Title    string `json:"title"`
	Children []any  `json:"children"` // organizations, then spaces
}

type orgNode struct {
	Type         string              `json:"type"` // organization
	Path         string              `json:"path"`
	Name         string              `json:"name"`
	Title        string              `json:"title"`
	Organization *store.Organization `json:"organization"`
	Children     []spaceNode         `json:"children,omitzero"` // left out in the root's listing
}

type spaceNode struct {
	Type     string       `json:"type"` // space
	Path     string       `json:"path"`
	Name     string       `json:"name"`
	Title    string       `json:"title"`
	Space    *store.Space `json:"space"`
	Children []childNode  `json:"children,omitzero"` // left out in the root's listing
}

type pageNode struct {
	Type string `json:"type"` // page
	*store.Page
	Children []childNode `json:"children"`
}

type childNode struct {
	Type string `json:"type"` // page
	store.PageNode
}

// place is what a path names: a page in a space, a space, an organization, or
// the root, which has none of them.
type place struct {
	org   *store.Organization // only when the path ends there
	space *store.Space
	page  *store.Page
}

// node finds what a path names and checks the user's role there.
func (s *server) node(r *http.Request, u *store.User, path string, min store.Role) (at place, err error) {
	path = strings.Trim(path, "/")
	if path == "" {
		return at, nil
	}
	names, orgID := strings.Split(path, "/"), int64(0)
	o, err := s.store.OrganizationByKey(r.Context(), names[0], u)
	if err == nil {
		if len(names) == 1 {
			at.org, err = s.organization(r, u, names[0])
			return at, err
		}
		names, orgID = names[1:], o.ID
	} else if !errors.Is(err, store.ErrNotFound) {
		return at, err
	}
	sp, err := s.store.SpaceByKey(r.Context(), orgID, names[0], u)
	if err != nil {
		return at, err
	}
	at.space = sp
	if err := authorize(sp, min); err != nil || len(names) == 1 {
		return at, err
	}
	at.page, err = s.store.PageByPath(r.Context(), sp.ID, names[1:])
	return at, err
}

// pageAt is node for requests that only make sense on a page.
func (s *server) pageAt(r *http.Request, u *store.User, min store.Role) (*store.Space, *store.Page, error) {
	at, err := s.node(r, u, r.PathValue("path"), min)
	if err == nil && at.page == nil {
		err = badRequest("that path is not a page; spaces are managed under /api/spaces")
	}
	return at.space, at.page, err
}

// children lists what is directly inside a path, or everything below it.
func (s *server) children(r *http.Request, sp *store.Space, path string, recursive bool) ([]childNode, error) {
	pages, err := s.store.ListPages(r.Context(), sp)
	if err != nil {
		return nil, err
	}
	out := []childNode{}
	for _, p := range pages {
		if rest, ok := strings.CutPrefix(p.Path, path+"/"); ok && (recursive || !strings.Contains(rest, "/")) {
			out = append(out, childNode{"page", p})
		}
	}
	return out, nil
}

func newSpaceNode(sp *store.Space) spaceNode {
	return spaceNode{Type: "space", Path: sp.Path, Name: strings.ToLower(sp.Key), Title: sp.Name, Space: sp}
}

func newOrgNode(o *store.Organization) orgNode {
	return orgNode{Type: "organization", Path: o.Path, Name: strings.ToLower(o.Key), Title: o.Name, Organization: o}
}

// getRoot lists organizations and the spaces that are in none. With ?recursive,
// the spaces of the organizations too. Pages are only listed from a space.
func (s *server) getRoot(w http.ResponseWriter, r *http.Request, u *store.User) error {
	spaces, err := s.store.ListSpaces(r.Context(), u)
	if err != nil {
		return err
	}
	orgs, err := s.store.ListOrganizations(r.Context(), u, spaces)
	if err != nil {
		return err
	}
	root := rootNode{Type: "root", Path: "/", Title: "Geeki", Children: []any{}}
	for _, o := range orgs {
		root.Children = append(root.Children, newOrgNode(o))
	}
	for _, sp := range spaces {
		if sp.Organization == nil || r.URL.Query().Has("recursive") {
			root.Children = append(root.Children, newSpaceNode(sp))
		}
	}
	return writeJSON(w, http.StatusOK, root)
}

func (s *server) getOrgNode(w http.ResponseWriter, r *http.Request, u *store.User, o *store.Organization) error {
	spaces, err := s.store.ListSpaces(r.Context(), u)
	if err != nil {
		return err
	}
	n := newOrgNode(o)
	n.Children = []spaceNode{}
	for _, sp := range spacesIn(spaces, o) {
		n.Children = append(n.Children, newSpaceNode(sp))
	}
	return writeJSON(w, http.StatusOK, n)
}

func (s *server) getNode(w http.ResponseWriter, r *http.Request, u *store.User) error {
	q := r.URL.Query()
	if q.Has("history") || q.Has("version") {
		return s.getHistory(w, r, u)
	}
	at, err := s.node(r, u, r.PathValue("path"), store.RoleViewer)
	switch {
	case err != nil:
		return err
	case at.org != nil:
		return s.getOrgNode(w, r, u, at.org)
	case at.space == nil:
		return s.getRoot(w, r, u)
	case at.page != nil:
		return s.writePage(w, r, at.space, at.page.ID, http.StatusOK)
	}
	n := newSpaceNode(at.space)
	if n.Children, err = s.children(r, at.space, n.Path, q.Has("recursive")); err != nil {
		return err
	}
	return writeJSON(w, http.StatusOK, n)
}

func (s *server) getHistory(w http.ResponseWriter, r *http.Request, u *store.User) error {
	_, p, err := s.pageAt(r, u, store.RoleViewer)
	if err != nil {
		return err
	}
	if v := r.URL.Query().Get("version"); v != "" {
		version, err := strconv.ParseInt(v, 10, 64)
		if err != nil {
			return store.ErrNotFound
		}
		rev, err := s.store.RevisionByVersion(r.Context(), p.ID, version)
		if err != nil {
			return err
		}
		return writeJSON(w, http.StatusOK, rev)
	}
	revisions, err := s.store.ListRevisions(r.Context(), p.ID)
	if err != nil {
		return err
	}
	return writeJSON(w, http.StatusOK, revisions)
}

func (s *server) writePage(w http.ResponseWriter, r *http.Request, sp *store.Space, id int64, status int) error {
	p, err := s.store.PageByID(r.Context(), id)
	if err != nil {
		return err
	}
	children, err := s.children(r, sp, p.Path, r.URL.Query().Has("recursive"))
	if err != nil {
		return err
	}
	return writeJSON(w, status, pageNode{"page", p, children})
}

type pageRequest struct {
	Title   string  `json:"title"`
	Content string  `json:"content"`
	Parent  *string `json:"parent"`  // updates only: the path to move to; left out, the page stays
	Version int64   `json:"version"` // updates only: the version being edited
}

func readPage(r *http.Request) (*pageRequest, error) {
	var req pageRequest
	if err := readJSON(r, &req); err != nil {
		return nil, err
	}
	req.Title = strings.TrimSpace(req.Title)
	if req.Title == "" || utf8.RuneCountInString(req.Title) > 200 {
		return nil, badRequest("page title must be 1-200 characters")
	}
	return &req, nil
}

// createPage adds a page inside the space or page named in the URL.
func (s *server) createPage(w http.ResponseWriter, r *http.Request, u *store.User) error {
	at, err := s.node(r, u, r.PathValue("path"), store.RoleEditor)
	if err != nil {
		return err
	}
	if at.space == nil {
		return badRequest("pages live inside a space; to create a space, use POST /api/spaces")
	}
	req, err := readPage(r)
	if err != nil {
		return err
	}
	var parentID *int64
	if at.page != nil {
		parentID = &at.page.ID
	}
	id, err := s.store.CreatePage(r.Context(), at.space.ID, parentID, req.Title, req.Content, u.ID)
	if err != nil {
		return err
	}
	return s.writePage(w, r, at.space, id, http.StatusCreated)
}

func (s *server) updatePage(w http.ResponseWriter, r *http.Request, u *store.User) error {
	sp, p, err := s.pageAt(r, u, store.RoleEditor)
	if err != nil {
		return err
	}
	req, err := readPage(r)
	if err != nil {
		return err
	}
	if req.Parent != nil {
		to, err := s.node(r, u, *req.Parent, store.RoleEditor)
		if err != nil {
			return err
		}
		if to.space == nil || to.space.ID != sp.ID {
			return store.ErrBadParent
		}
		p.ParentID = nil
		if to.page != nil {
			p.ParentID = &to.page.ID
		}
	}
	p.Title, p.Content, p.Version = req.Title, req.Content, req.Version
	if err := s.store.UpdatePage(r.Context(), p, u.ID); err != nil {
		return err
	}
	return s.writePage(w, r, sp, p.ID, http.StatusOK)
}

func (s *server) deletePage(w http.ResponseWriter, r *http.Request, u *store.User) error {
	_, p, err := s.pageAt(r, u, store.RoleEditor)
	if err != nil {
		return err
	}
	if err := s.store.DeletePage(r.Context(), p); err != nil {
		return err
	}
	w.WriteHeader(http.StatusNoContent)
	return nil
}

// getPageByID answers the same as the page's path.
func (s *server) getPageByID(w http.ResponseWriter, r *http.Request, u *store.User) error {
	id, err := pathID(r, "id")
	if err != nil {
		return err
	}
	p, err := s.store.PageByID(r.Context(), id)
	if err != nil {
		return err
	}
	sp, err := s.store.SpaceByID(r.Context(), p.SpaceID, u)
	if err != nil {
		return err
	}
	if err := authorize(sp, store.RoleViewer); err != nil {
		return err
	}
	return s.writePage(w, r, sp, id, http.StatusOK)
}
