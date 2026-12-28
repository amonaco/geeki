package store

import (
	"context"
	"database/sql"
)

type Comment struct {
	ID          int64    `json:"id"`
	PageID      int64    `json:"pageId"`
	Content     string   `json:"content"`   // Markdown
	Kaizen      bool     `json:"kaizen"`    // a kaizenment: it also signals a need for change
	Kaizepted   bool     `json:"kaizepted"` // accepted by a space admin; until then a kaizenment is pending
	KaizeptedBy *UserRef `json:"kaizeptedBy"`
	KaizeptedAt *int64   `json:"kaizeptedAt"`
	Author      UserRef  `json:"author"`
	CreatedAt   int64    `json:"createdAt"`
	UpdatedAt   int64    `json:"updatedAt"`
}

const commentQuery = `SELECT c.id, c.page_id, c.content, c.kaizen, c.created_at, c.updated_at,
		a.id, a.username, a.display_name, r.id, r.username, r.display_name, c.kaizepted, c.kaizepted_at
	FROM comments c JOIN users a ON a.id = c.author_id
	LEFT JOIN users r ON r.id = c.kaizepted_by `

func scanComment(row scanner) (*Comment, error) {
	var (
		c              Comment
		byID           sql.NullInt64
		byName, byDisp sql.NullString
	)
	if err := row.Scan(&c.ID, &c.PageID, &c.Content, &c.Kaizen, &c.CreatedAt, &c.UpdatedAt,
		&c.Author.ID, &c.Author.Username, &c.Author.DisplayName, &byID, &byName, &byDisp, &c.Kaizepted, &c.KaizeptedAt); err != nil {
		return nil, mapErr(err)
	}
	if byID.Valid {
		c.KaizeptedBy = &UserRef{byID.Int64, byName.String, byDisp.String}
	}
	return &c, nil
}

// ListComments returns the comments on one page, or on every page of the space
// when pageID is 0, oldest first.
func (s *Store) ListComments(ctx context.Context, spaceID, pageID int64, kaizenOnly bool) ([]*Comment, error) {
	rows, err := s.db.QueryContext(ctx, commentQuery+`JOIN pages p ON p.id = c.page_id
		WHERE p.space_id = ?1 AND (?2 = 0 OR p.id = ?2) AND (NOT ?3 OR c.kaizen) ORDER BY c.id`, spaceID, pageID, kaizenOnly)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []*Comment{}
	for rows.Next() {
		c, err := scanComment(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, c)
	}
	return out, rows.Err()
}

func (s *Store) CommentByID(ctx context.Context, id int64) (*Comment, error) {
	return scanComment(s.db.QueryRowContext(ctx, commentQuery+`WHERE c.id = ?`, id))
}

func (s *Store) CreateComment(ctx context.Context, pageID, authorID int64, content string, kaizen bool) (*Comment, error) {
	t := now()
	res, err := s.db.ExecContext(ctx, `INSERT INTO comments (page_id, author_id, content, kaizen, created_at, updated_at)
		VALUES (?, ?, ?, ?, ?, ?)`, pageID, authorID, content, kaizen, t, t)
	if err != nil {
		return nil, mapErr(err)
	}
	id, err := res.LastInsertId()
	if err != nil {
		return nil, err
	}
	return s.CommentByID(ctx, id)
}

// EditComment saves what the author wrote. What was kaizepted is the
// earlier text, so the comment is pending again if anything changed.
func (s *Store) EditComment(ctx context.Context, id int64, content string, kaizen bool) error {
	return affected(s.db.ExecContext(ctx, `UPDATE comments SET
			kaizepted = CASE WHEN content = ?2 AND kaizen = ?3 THEN kaizepted ELSE 0 END,
			kaizepted_by = CASE WHEN content = ?2 AND kaizen = ?3 THEN kaizepted_by END,
			kaizepted_at = CASE WHEN content = ?2 AND kaizen = ?3 THEN kaizepted_at END,
			updated_at = CASE WHEN content = ?2 THEN updated_at ELSE ?4 END,
			content = ?2, kaizen = ?3
		WHERE id = ?1`, id, content, kaizen, now()))
}

// KaizeptComment kaizepts a kaizenment, or makes it pending again when adminID
// is nil. Other comments are not found.
func (s *Store) KaizeptComment(ctx context.Context, id int64, adminID *int64) error {
	var at *int64
	if adminID != nil {
		t := now()
		at = &t
	}
	return affected(s.db.ExecContext(ctx, `UPDATE comments SET kaizepted = ?, kaizepted_by = ?, kaizepted_at = ? WHERE id = ? AND kaizen`,
		adminID != nil, adminID, at, id))
}

func (s *Store) DeleteComment(ctx context.Context, id int64) error {
	return affected(s.db.ExecContext(ctx, `DELETE FROM comments WHERE id = ?`, id))
}
