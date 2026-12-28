package store

import (
	"context"
	"database/sql"
)

// PageNode is a page as it appears in the space tree.
type PageNode struct {
	ID       int64  `json:"id"` // never changes, unlike Path
	ParentID *int64 `json:"parentId"`
	Path     string `json:"path"` // /ops/guides/deploying
	Name     string `json:"name"` // the last part of Path
	Title    string `json:"title"`
}

type Page struct {
	PageNode
	SpaceID   int64   `json:"-"`
	SpaceKey  string  `json:"spaceKey"`
	Content   string  `json:"content"` // Markdown
	Version   int64   `json:"version"`
	CreatedBy UserRef `json:"createdBy"`
	UpdatedBy UserRef `json:"updatedBy"`
	CreatedAt int64   `json:"createdAt"`
	UpdatedAt int64   `json:"updatedAt"`
}

// ListPages returns every page of a space, sorted by title.
func (s *Store) ListPages(ctx context.Context, sp *Space) ([]PageNode, error) {
	rows, err := s.db.QueryContext(ctx, `SELECT id, parent_id, slug, title FROM pages WHERE space_id = ? ORDER BY title, id`, sp.ID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []PageNode{}
	index := map[int64]int{}
	for rows.Next() {
		var p PageNode
		if err := rows.Scan(&p.ID, &p.ParentID, &p.Name, &p.Title); err != nil {
			return nil, err
		}
		index[p.ID] = len(out)
		out = append(out, p)
	}
	var path func(i int) string
	path = func(i int) string {
		p := &out[i]
		if p.Path == "" {
			parent := sp.Path
			if p.ParentID != nil {
				parent = path(index[*p.ParentID])
			}
			p.Path = parent + "/" + p.Name
		}
		return p.Path
	}
	for i := range out {
		path(i)
	}
	return out, rows.Err()
}

func (s *Store) PageByID(ctx context.Context, id int64) (*Page, error) {
	var (
		p   Page
		org string
	)
	err := s.db.QueryRowContext(ctx, `SELECT p.id, p.parent_id, p.slug, p.title, p.space_id, sp.key, COALESCE(o.key, ''), p.content, p.version,
			p.created_at, p.updated_at, c.id, c.username, c.display_name, e.id, e.username, e.display_name
		FROM pages p JOIN spaces sp ON sp.id = p.space_id LEFT JOIN organizations o ON o.id = sp.org_id
		JOIN users c ON c.id = p.created_by JOIN users e ON e.id = p.updated_by
		WHERE p.id = ?`, id).Scan(&p.ID, &p.ParentID, &p.Name, &p.Title, &p.SpaceID, &p.SpaceKey, &org, &p.Content, &p.Version,
		&p.CreatedAt, &p.UpdatedAt, &p.CreatedBy.ID, &p.CreatedBy.Username, &p.CreatedBy.DisplayName,
		&p.UpdatedBy.ID, &p.UpdatedBy.Username, &p.UpdatedBy.DisplayName)
	if err != nil {
		return nil, mapErr(err)
	}
	if p.Path, err = s.pagePath(ctx, SpacePath(org, p.SpaceKey), p.ID); err != nil {
		return nil, err
	}
	return &p, nil
}

// CreatePage inserts a page and returns its ID.
func (s *Store) CreatePage(ctx context.Context, spaceID int64, parentID *int64, title, content string, authorID int64) (int64, error) {
	var id int64
	err := s.tx(ctx, func(tx *sql.Tx) error {
		if err := checkParent(ctx, tx, spaceID, 0, parentID); err != nil {
			return err
		}
		slug, err := claimName(ctx, tx, spaceID, parentID, title, 0)
		if err != nil {
			return err
		}
		t := now()
		res, err := tx.ExecContext(ctx, `INSERT INTO pages
			(space_id, parent_id, slug, title, content, created_by, updated_by, created_at, updated_at)
			VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?)`, spaceID, parentID, slug, title, content, authorID, authorID, t, t)
		if err != nil {
			return mapErr(err)
		}
		if id, err = res.LastInsertId(); err != nil {
			return err
		}
		return addRevision(ctx, tx, id)
	})
	return id, err
}

// UpdatePage saves p over the version it was loaded at, and fails with
// ErrVersionConflict if someone else saved in between. A new title or parent
// changes the page's path; the old one becomes an alias.
func (s *Store) UpdatePage(ctx context.Context, p *Page, authorID int64) error {
	return s.tx(ctx, func(tx *sql.Tx) error {
		var (
			old     PageNode
			version int64
		)
		if err := tx.QueryRowContext(ctx, `SELECT parent_id, slug, title, version FROM pages WHERE id = ?`, p.ID).
			Scan(&old.ParentID, &old.Name, &old.Title, &version); err != nil {
			return mapErr(err)
		}
		if version != p.Version {
			return ErrVersionConflict
		}
		if err := checkParent(ctx, tx, p.SpaceID, p.ID, p.ParentID); err != nil {
			return err
		}
		slug, moved := old.Name, parentKey(old.ParentID) != parentKey(p.ParentID)
		if moved || p.Title != old.Title {
			name, err := claimName(ctx, tx, p.SpaceID, p.ParentID, p.Title, p.ID)
			if err != nil {
				return err
			}
			if moved || slugify(p.Title) != slugify(old.Title) {
				slug = name
			}
		}
		if _, err := tx.ExecContext(ctx, `UPDATE pages SET parent_id = ?, slug = ?, title = ?, content = ?,
			version = version + 1, updated_by = ?, updated_at = ? WHERE id = ?`,
			p.ParentID, slug, p.Title, p.Content, authorID, now(), p.ID); err != nil {
			return mapErr(err)
		}
		if moved || slug != old.Name {
			if _, err := tx.ExecContext(ctx, `INSERT INTO page_aliases (space_id, parent_id, slug, page_id) VALUES (?, ?, ?, ?)
				ON CONFLICT (space_id, parent_id, slug) DO UPDATE SET page_id = excluded.page_id`,
				p.SpaceID, parentKey(old.ParentID), old.Name, p.ID); err != nil {
				return err
			}
		}
		return addRevision(ctx, tx, p.ID)
	})
}

// DeletePage removes a page and moves its children up one level.
func (s *Store) DeletePage(ctx context.Context, p *Page) error {
	return s.tx(ctx, func(tx *sql.Tx) error {
		// Free the name first: a child may need it. No real page has an empty one.
		if err := affected(tx.ExecContext(ctx, `UPDATE pages SET slug = '' WHERE id = ?`, p.ID)); err != nil {
			return err
		}
		children, err := childrenOf(ctx, tx, p.ID)
		if err != nil {
			return err
		}
		for _, c := range children {
			slug, err := freeSlug(ctx, tx, p.SpaceID, p.ParentID, c.Title, c.ID)
			if err != nil {
				return err
			}
			if _, err := tx.ExecContext(ctx, `UPDATE pages SET parent_id = ?, slug = ? WHERE id = ?`, p.ParentID, slug, c.ID); err != nil {
				return mapErr(err)
			}
		}
		// SQLite may give a later page this ID, so nothing may still refer to it.
		if _, err := tx.ExecContext(ctx, `DELETE FROM page_aliases WHERE parent_id = ?`, p.ID); err != nil {
			return err
		}
		return affected(tx.ExecContext(ctx, `DELETE FROM pages WHERE id = ?`, p.ID))
	})
}

func childrenOf(ctx context.Context, tx *sql.Tx, id int64) ([]PageNode, error) {
	rows, err := tx.QueryContext(ctx, `SELECT id, title FROM pages WHERE parent_id = ? ORDER BY id`, id)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []PageNode
	for rows.Next() {
		var p PageNode
		if err := rows.Scan(&p.ID, &p.Title); err != nil {
			return nil, err
		}
		out = append(out, p)
	}
	return out, rows.Err()
}

// Revision is a page as it was saved at one version.
type Revision struct {
	Version   int64   `json:"version"`
	Title     string  `json:"title"`
	Author    UserRef `json:"author"`
	CreatedAt int64   `json:"createdAt"`
}

type RevisionContent struct {
	Revision
	Content string `json:"content"` // Markdown
}

// ListRevisions returns every version of a page, newest first, without content.
func (s *Store) ListRevisions(ctx context.Context, pageID int64) ([]Revision, error) {
	rows, err := s.db.QueryContext(ctx, `SELECT r.version, r.title, r.created_at, u.id, u.username, u.display_name
		FROM page_revisions r JOIN users u ON u.id = r.author_id
		WHERE r.page_id = ? ORDER BY r.version DESC`, pageID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []Revision{}
	for rows.Next() {
		var r Revision
		if err := rows.Scan(&r.Version, &r.Title, &r.CreatedAt, &r.Author.ID, &r.Author.Username, &r.Author.DisplayName); err != nil {
			return nil, err
		}
		out = append(out, r)
	}
	return out, rows.Err()
}

func (s *Store) RevisionByVersion(ctx context.Context, pageID, version int64) (*RevisionContent, error) {
	var r RevisionContent
	err := s.db.QueryRowContext(ctx, `SELECT r.version, r.title, r.content, r.created_at, u.id, u.username, u.display_name
		FROM page_revisions r JOIN users u ON u.id = r.author_id
		WHERE r.page_id = ? AND r.version = ?`, pageID, version).Scan(&r.Version, &r.Title, &r.Content, &r.CreatedAt,
		&r.Author.ID, &r.Author.Username, &r.Author.DisplayName)
	if err != nil {
		return nil, mapErr(err)
	}
	return &r, nil
}

func addRevision(ctx context.Context, tx *sql.Tx, pageID int64) error {
	_, err := tx.ExecContext(ctx, `INSERT INTO page_revisions (page_id, version, title, content, author_id, created_at)
		SELECT id, version, title, content, updated_by, updated_at FROM pages WHERE id = ?`, pageID)
	return err
}

// checkParent walks up from the proposed parent: it must be in the space, and
// pageID (0 for a new page) must not be among its ancestors.
func checkParent(ctx context.Context, tx *sql.Tx, spaceID, pageID int64, parentID *int64) error {
	if parentID == nil {
		return nil
	}
	var ok bool
	err := tx.QueryRowContext(ctx, `
		WITH RECURSIVE up(id, parent_id) AS (
			SELECT id, parent_id FROM pages WHERE id = ? AND space_id = ?
			UNION
			SELECT p.id, p.parent_id FROM pages p JOIN up ON p.id = up.parent_id
		)
		SELECT EXISTS (SELECT 1 FROM up) AND NOT EXISTS (SELECT 1 FROM up WHERE id = ?)`,
		*parentID, spaceID, pageID).Scan(&ok)
	if err != nil {
		return err
	}
	if !ok {
		return ErrBadParent
	}
	return nil
}
