package store

import (
	"context"
	"database/sql"
	"errors"
	"log"
)

// migrate upgrades older databases, changing everything or nothing:
//   - before pages had paths: it names every page after its title and drops the
//     rule that titles are unique per space;
//   - before organizations: it drops the rule that space keys are unique
//     everywhere. All spaces stay at the root.
//
// SQLite cannot drop those rules, so the tables are rebuilt from schema.sql.
func migrate(ctx context.Context, db *sql.DB) (err error) {
	conn, err := db.Conn(ctx)
	if err != nil {
		return err
	}
	defer conn.Close()
	lacks := func(table, column string) (old bool, err error) {
		err = conn.QueryRowContext(ctx, `SELECT EXISTS (SELECT 1 FROM sqlite_master WHERE type = 'table' AND name = ?)
			AND NOT EXISTS (SELECT 1 FROM pragma_table_info(?) WHERE name = ?)`, table, table, column).Scan(&old)
		return old, err
	}
	oldPages, err := lacks("pages", "slug")
	if err != nil {
		return err
	}
	oldSpaces, err := lacks("spaces", "org_id")
	if err != nil || !oldPages && !oldSpaces {
		return err
	}

	// Without this, dropping a table would delete what refers to it. It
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

	// Both tables make way before schema.sql runs, as it expects the new ones.
	var before, after string
	if oldPages {
		before += `CREATE TEMP TABLE old_pages AS SELECT * FROM pages; DROP TABLE pages; `
	}
	if oldSpaces {
		before += `CREATE TEMP TABLE old_spaces AS SELECT * FROM spaces; DROP TABLE spaces; `
		after = `INSERT INTO spaces (id, key, name, description, default_role, owner_id, created_at)
			SELECT id, key, name, description, default_role, owner_id, created_at FROM old_spaces;
			DROP TABLE old_spaces;`
	}
	if _, err := tx.ExecContext(ctx, before+schema+after); err != nil {
		return err
	}
	if oldPages {
		if err := namePages(ctx, tx); err != nil {
			return err
		}
	}
	var broken int
	if err := tx.QueryRowContext(ctx, `SELECT COUNT(*) FROM pragma_foreign_key_check`).Scan(&broken); err != nil {
		return err
	}
	if broken > 0 {
		return errors.New("references do not match up; nothing was changed")
	}
	if err := tx.Commit(); err != nil {
		return err
	}
	log.Print("database upgraded")
	return nil
}

// namePages fills the new pages table from old_pages.
func namePages(ctx context.Context, tx *sql.Tx) error {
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
	_, err = tx.ExecContext(ctx, `DROP TABLE old_pages`)
	return err
}
