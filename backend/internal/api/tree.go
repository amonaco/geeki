package api

import (
	"net/http"
	"strconv"
	"strings"
	"unicode/utf8"

	"geeki/internal/store"
)

// Every node has a type, path, name, title and children; spaces and pages add
// their own details.
type rootNode struct {
	Type     string      `json:"type"` // root
	Path     string      `json:"path"`
	Name     string      `json:"name"`
	Title    string      `json:"title"`
	Children []spaceNode `json:"children"`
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

// node finds what the URL path names and checks the user's role there. The root
// gives neither a space nor a page, a space gives no page.
func (s *server) node(r *http.Request, u *store.User, path string, min store.Role) (*store.Space, *store.Page, error) {
	path = strings.Trim(path, "/")
	if path == "" {
		return nil, nil, nil
	}
	names := strings.Split(path, "/")
	sp, err := s.store.SpaceByKey(r.Context(), names[0], u)
	if err != nil {
		return nil, nil, err
	}
	if err := authorize(sp, min); err != nil || len(names) == 1 {
		return sp, nil, err
	}
	p, err := s.store.PageByPath(r.Context(), sp.ID, names[1:])
	return sp, p, err
}

// pageAt is node for requests that only make sense on a page.
func (s *server) pageAt(r *http.Request, u *store.User, min store.Role) (*store.Space, *store.Page, error) {
	sp, p, err := s.node(r, u, r.PathValue("path"), min)
	if err == nil && p == nil {
		err = badRequest("that path is not a page; spaces are managed under /api/spaces")
	}
	return sp, p, err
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
	return spaceNode{Type: "space", Path: store.SpacePath(sp.Key), Name: strings.ToLower(sp.Key), Title: sp.Name, Space: sp}
}

func (s *server) getNode(w http.ResponseWriter, r *http.Request, u *store.User) error {
	q := r.URL.Query()
	if q.Has("history") || q.Has("version") {
		return s.getHistory(w, r, u)
	}
	sp, p, err := s.node(r, u, r.PathValue("path"), store.RoleViewer)
	if err != nil {
		return err
	}
	if sp == nil {
		spaces, err := s.store.ListSpaces(r.Context(), u)
		if err != nil {
			return err
		}
		root := rootNode{Type: "root", Path: "/", Title: "Geeki", Children: []spaceNode{}}
		for _, sp := range spaces {
			root.Children = append(root.Children, newSpaceNode(sp))
		}
		return writeJSON(w, http.StatusOK, root)
	}
	if p == nil {
		n := newSpaceNode(sp)
		if n.Children, err = s.children(r, sp, n.Path, q.Has("recursive")); err != nil {
			return err
		}
		return writeJSON(w, http.StatusOK, n)
	}
	return s.writePage(w, r, sp, p.ID, http.StatusOK)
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
	sp, parent, err := s.node(r, u, r.PathValue("path"), store.RoleEditor)
	if err != nil {
		return err
	}
	if sp == nil {
		return badRequest("pages live inside a space; to create a space, use POST /api/spaces")
	}
	req, err := readPage(r)
	if err != nil {
		return err
	}
	var parentID *int64
	if parent != nil {
		parentID = &parent.ID
	}
	id, err := s.store.CreatePage(r.Context(), sp.ID, parentID, req.Title, req.Content, u.ID)
	if err != nil {
		return err
	}
	return s.writePage(w, r, sp, id, http.StatusCreated)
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
		toSpace, to, err := s.node(r, u, *req.Parent, store.RoleEditor)
		if err != nil {
			return err
		}
		if toSpace == nil || toSpace.ID != sp.ID {
			return store.ErrBadParent
		}
		p.ParentID = nil
		if to != nil {
			p.ParentID = &to.ID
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
