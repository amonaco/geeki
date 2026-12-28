package api

import (
	"net/http"
	"strings"
	"unicode/utf8"

	"geeki/internal/store"
)

const maxComment = 10000 // characters

type commentNode struct {
	*store.Comment
	Page store.PageNode `json:"page"`
}

func cleanComment(content string) (string, error) {
	content = strings.TrimSpace(content)
	if content == "" || utf8.RuneCountInString(content) > maxComment {
		return "", badRequest("a comment must be 1-10000 characters")
	}
	return content, nil
}

// listComments gives the comments on a page or, for a space, on all its pages.
// With ?kaizen, only those that suggest an improvement.
func (s *server) listComments(w http.ResponseWriter, r *http.Request, u *store.User) error {
	at, err := s.node(r, u, r.PathValue("path"), store.RoleViewer)
	if err != nil {
		return err
	}
	if at.space == nil {
		return badRequest("comments are on pages; ask for a page or a space")
	}
	pageID := int64(0)
	if at.page != nil {
		pageID = at.page.ID
	}
	comments, err := s.store.ListComments(r.Context(), at.space.ID, pageID, r.URL.Query().Has("kaizen"))
	if err != nil {
		return err
	}
	pages, err := s.store.ListPages(r.Context(), at.space)
	if err != nil {
		return err
	}
	byID := map[int64]store.PageNode{}
	for _, p := range pages {
		byID[p.ID] = p
	}
	out := []commentNode{}
	for _, c := range comments {
		if p, ok := byID[c.PageID]; ok { // or it was deleted just now
			out = append(out, commentNode{c, p})
		}
	}
	return writeJSON(w, http.StatusOK, out)
}

// createComment is for everyone who can read the page.
func (s *server) createComment(w http.ResponseWriter, r *http.Request, u *store.User) error {
	at, err := s.node(r, u, r.PathValue("path"), store.RoleViewer)
	if err != nil {
		return err
	}
	if at.page == nil {
		return badRequest("only pages can have comments")
	}
	var req struct {
		Content string
		Kaizen  bool
	}
	if err := readJSON(r, &req); err != nil {
		return err
	}
	content, err := cleanComment(req.Content)
	if err != nil {
		return err
	}
	c, err := s.store.CreateComment(r.Context(), at.page.ID, u.ID, content, req.Kaizen)
	if err != nil {
		return err
	}
	return writeJSON(w, http.StatusCreated, commentNode{c, at.page.PageNode})
}

// comment loads the one in the URL, for users who can read its page.
func (s *server) comment(r *http.Request, u *store.User) (*store.Comment, *store.Page, *store.Space, error) {
	id, err := pathID(r, "id")
	if err != nil {
		return nil, nil, nil, err
	}
	c, err := s.store.CommentByID(r.Context(), id)
	if err != nil {
		return nil, nil, nil, err
	}
	p, err := s.store.PageByID(r.Context(), c.PageID)
	if err != nil {
		return nil, nil, nil, err
	}
	sp, err := s.store.SpaceByID(r.Context(), p.SpaceID, u)
	if err != nil {
		return nil, nil, nil, err
	}
	return c, p, sp, authorize(sp, store.RoleViewer)
}

// updateComment lets authors change what they wrote, and space admins kaizept
// kaizen comments. Nobody can change someone else's words.
func (s *server) updateComment(w http.ResponseWriter, r *http.Request, u *store.User) error {
	c, p, sp, err := s.comment(r, u)
	if err != nil {
		return err
	}
	var req struct {
		Content           *string
		Kaizen, Kaizepted *bool
	}
	if err := readJSON(r, &req); err != nil {
		return err
	}
	edits := req.Content != nil || req.Kaizen != nil
	if edits && req.Kaizepted != nil {
		return badRequest("edit and kaizept a comment in separate requests")
	}
	if edits && c.Author.ID != u.ID || req.Kaizepted != nil && sp.Role != store.RoleAdmin {
		return errForbidden
	}
	if edits {
		set(&c.Content, req.Content)
		set(&c.Kaizen, req.Kaizen)
		content, err := cleanComment(c.Content)
		if err != nil {
			return err
		}
		if err := s.store.EditComment(r.Context(), c.ID, content, c.Kaizen); err != nil {
			return err
		}
	}
	if req.Kaizepted != nil {
		if !c.Kaizen {
			return badRequest("only kaizen comments are kaizepted")
		}
		var admin *int64
		if *req.Kaizepted {
			admin = &u.ID
		}
		if err := s.store.KaizeptComment(r.Context(), c.ID, admin); err != nil {
			return err
		}
	}
	if c, err = s.store.CommentByID(r.Context(), c.ID); err != nil {
		return err
	}
	return writeJSON(w, http.StatusOK, commentNode{c, p.PageNode})
}

func (s *server) deleteComment(w http.ResponseWriter, r *http.Request, u *store.User) error {
	c, _, sp, err := s.comment(r, u)
	if err != nil {
		return err
	}
	if c.Author.ID != u.ID && sp.Role != store.RoleAdmin {
		return errForbidden
	}
	if err := s.store.DeleteComment(r.Context(), c.ID); err != nil {
		return err
	}
	w.WriteHeader(http.StatusNoContent)
	return nil
}
