package store

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"strings"
	"unicode"
)

// slugify turns a title into a name for use in a path: lower-case letters and
// digits of any script, with single hyphens between words.
func slugify(title string) string {
	words := strings.FieldsFunc(strings.ToLower(title), func(r rune) bool {
		return !unicode.IsLetter(r) && !unicode.IsDigit(r) && !unicode.IsMark(r)
	})
	if len(words) == 0 {
		return "page"
	}
	return strings.Join(words, "-")
}

// parentKey is how indexes and aliases write "no parent": the top of a space
// for a page, and the root for a space.
func parentKey(parentID *int64) int64 {
	if parentID == nil {
		return 0
	}
	return *parentID
}

// freeSlug names a page after its title, adding a number if a sibling with a
// different title has the same name ("C" and "C++" are both "c"). The page
// itself, pageID, is not counted as a sibling.
func freeSlug(ctx context.Context, tx *sql.Tx, spaceID int64, parentID *int64, title string, pageID int64) (string, error) {
	base := slugify(title)
	for n := 1; ; n++ {
		slug := base
		if n > 1 {
			slug = fmt.Sprintf("%s-%d", base, n)
		}
		var taken bool
		if err := tx.QueryRowContext(ctx, `SELECT EXISTS (SELECT 1 FROM pages
			WHERE space_id = ? AND COALESCE(parent_id, 0) = ? AND slug = ? AND id <> ?)`,
			spaceID, parentKey(parentID), slug, pageID).Scan(&taken); err != nil || !taken {
			return slug, err
		}
	}
}

// claimName is freeSlug for a title someone chose: a sibling may not have it.
func claimName(ctx context.Context, tx *sql.Tx, spaceID int64, parentID *int64, title string, pageID int64) (string, error) {
	var taken bool
	if err := tx.QueryRowContext(ctx, `SELECT EXISTS (SELECT 1 FROM pages
		WHERE space_id = ? AND COALESCE(parent_id, 0) = ? AND title = ? AND id <> ?)`,
		spaceID, parentKey(parentID), title, pageID).Scan(&taken); err != nil {
		return "", err
	}
	if taken {
		return "", ErrTitleTaken
	}
	return freeSlug(ctx, tx, spaceID, parentID, title, pageID)
}

// PageByPath walks down from the top of a space, one name at a time. Names that
// no longer exist are looked up among the aliases, so the page that is found
// may have a different Path.
func (s *Store) PageByPath(ctx context.Context, spaceID int64, names []string) (*Page, error) {
	var id int64
	for _, name := range names {
		slug, parent := strings.ToLower(name), id
		err := s.db.QueryRowContext(ctx, `SELECT id FROM pages
			WHERE space_id = ? AND COALESCE(parent_id, 0) = ? AND slug = ?`, spaceID, parent, slug).Scan(&id)
		if errors.Is(err, sql.ErrNoRows) {
			err = s.db.QueryRowContext(ctx, `SELECT page_id FROM page_aliases
				WHERE space_id = ? AND parent_id = ? AND slug = ?`, spaceID, parent, slug).Scan(&id)
		}
		if err != nil {
			return nil, mapErr(err)
		}
	}
	return s.PageByID(ctx, id)
}

// pagePath builds a page's path by walking up to the top of its space.
func (s *Store) pagePath(ctx context.Context, spacePath string, id int64) (string, error) {
	rows, err := s.db.QueryContext(ctx, `
		WITH RECURSIVE up(parent_id, slug, height) AS (
			SELECT parent_id, slug, 0 FROM pages WHERE id = ?
			UNION ALL
			SELECT p.parent_id, p.slug, up.height + 1 FROM pages p JOIN up ON p.id = up.parent_id
		)
		SELECT slug FROM up ORDER BY height DESC`, id)
	if err != nil {
		return "", err
	}
	defer rows.Close()
	path := spacePath
	for rows.Next() {
		var slug string
		if err := rows.Scan(&slug); err != nil {
			return "", err
		}
		path += "/" + slug
	}
	return path, rows.Err()
}

// SpacePath is where a space lives. Keys ignore case, and paths are lower case.
// The organization is empty for a space at the root.
func SpacePath(org, key string) string {
	if org == "" {
		return "/" + strings.ToLower(key)
	}
	return "/" + strings.ToLower(org+"/"+key)
}
