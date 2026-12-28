package store

import (
	"context"
	"database/sql"
	"errors"
	"log"
)

// migratePaths upgrades a database from before pages had paths: it names every
// page after its title and drops the rule that titles are unique per space.
// SQLite cannot drop that constraint, so the table is rebuilt from schema.sql.
func migratePaths(ctx context.Context, db *sql.DB) (err error) {
	conn, err := db.Conn(ctx)
	if err != nil {
		return err
	}
	defer conn.Close()
	var old bool
	if err := conn.QueryRowContext(ctx, `SELECT EXISTS (SELECT 1 FROM sqlite_master WHERE type = 'table' AND name = 'pages')
		AND NOT EXISTS (SELECT 1 FROM pragma_table_info('pages') WHERE name = 'slug')`).Scan(&old); err != nil || !old {
		return err
	}

	// Without this, dropping the table would delete every revision with it. It
	// has no effect inside a transaction, so it is set around this one.
	if _, err := conn.ExecContext(ctx, `PRAGMA foreign_keys = 0`); err != nil {
		return err
	}
	defer func() {
		_, e := conn.ExecContext(ctx, `PRAGMA foreign_keys = 1`)
		err = errors.Join(err, e)
	}()
	tx, err := conn.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()

	if _, err := tx.ExecContext(ctx, `CREATE TEMP TABLE old_pages AS SELECT * FROM pages; DROP TABLE pages; `+schema); err != nil {
		return err
	}
	type row struct {
		id, spaceID int64
		parentID    *int64
		title       string
	}
	var pages []row
	rows, err := tx.QueryContext(ctx, `SELECT id, space_id, parent_id, title FROM old_pages ORDER BY id`)
	if err != nil {
		return err
	}
	defer rows.Close()
	for rows.Next() {
		var p row
		if err := rows.Scan(&p.id, &p.spaceID, &p.parentID, &p.title); err != nil {
			return err
		}
		pages = append(pages, p)
	}
	if err := rows.Err(); err != nil {
		return err
	}
	for _, p := range pages {
		slug, err := freeSlug(ctx, tx, p.spaceID, p.parentID, p.title, p.id)
		if err != nil {
			return err
		}
		if _, err := tx.ExecContext(ctx, `INSERT INTO pages
			(id, space_id, parent_id, slug, title, content, version, created_by, updated_by, created_at, updated_at)
			SELECT id, space_id, parent_id, ?, title, content, version, created_by, updated_by, created_at, updated_at
			FROM old_pages WHERE id = ?`, slug, p.id); err != nil {
			return err
		}
	}
	var broken int
	if err := tx.QueryRowContext(ctx, `SELECT COUNT(*) FROM pragma_foreign_key_check`).Scan(&broken); err != nil {
		return err
	}
	if broken > 0 {
		return errors.New("page references do not match up; nothing was changed")
	}
	if _, err := tx.ExecContext(ctx, `DROP TABLE old_pages`); err != nil {
		return err
	}
	if err := tx.Commit(); err != nil {
		return err
	}
	log.Printf("database upgraded: %d pages now have a path", len(pages))
	return nil
}
