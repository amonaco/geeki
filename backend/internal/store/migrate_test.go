package store

import (
	"context"
	"database/sql"
	"path/filepath"
	"testing"
)

// A database from before pages had paths must open with nothing lost.
func TestMigratePaths(t *testing.T) {
	file := filepath.Join(t.TempDir(), "old.db")
	db, err := sql.Open("sqlite", "file:"+file+"?_pragma=foreign_keys(1)")
	if err != nil {
		t.Fatal(err)
	}
	if _, err := db.Exec(`
		CREATE TABLE users (id INTEGER PRIMARY KEY, username TEXT NOT NULL UNIQUE COLLATE NOCASE, email TEXT NOT NULL UNIQUE COLLATE NOCASE,
			display_name TEXT NOT NULL, job_title TEXT NOT NULL DEFAULT '', bio TEXT NOT NULL DEFAULT '', password_hash TEXT NOT NULL,
			is_admin INTEGER NOT NULL DEFAULT 0, is_active INTEGER NOT NULL DEFAULT 1, created_at INTEGER NOT NULL);
		CREATE TABLE spaces (id INTEGER PRIMARY KEY, key TEXT NOT NULL UNIQUE COLLATE NOCASE, name TEXT NOT NULL, description TEXT NOT NULL DEFAULT '',
			default_role TEXT NOT NULL DEFAULT '', owner_id INTEGER UNIQUE REFERENCES users(id), created_at INTEGER NOT NULL);
		CREATE TABLE pages (id INTEGER PRIMARY KEY, space_id INTEGER NOT NULL REFERENCES spaces(id) ON DELETE CASCADE,
			parent_id INTEGER REFERENCES pages(id), title TEXT NOT NULL COLLATE NOCASE, content TEXT NOT NULL, version INTEGER NOT NULL DEFAULT 1,
			created_by INTEGER NOT NULL REFERENCES users(id), updated_by INTEGER NOT NULL REFERENCES users(id),
			created_at INTEGER NOT NULL, updated_at INTEGER NOT NULL, UNIQUE (space_id, title));
		CREATE INDEX pages_parent ON pages(parent_id);
		CREATE TABLE page_revisions (page_id INTEGER NOT NULL REFERENCES pages(id) ON DELETE CASCADE, version INTEGER NOT NULL, title TEXT NOT NULL,
			content TEXT NOT NULL, author_id INTEGER NOT NULL REFERENCES users(id), created_at INTEGER NOT NULL, PRIMARY KEY (page_id, version));
		INSERT INTO users (id, username, email, display_name, password_hash, created_at) VALUES (1, 'ada', 'a@example.com', 'Ada', '', 0);
		INSERT INTO spaces (id, key, name, created_at) VALUES (1, 'OPS', 'Operations', 0);
		INSERT INTO pages VALUES (7, 1, NULL, 'C', 'c', 1, 1, 1, 5, 6);
		INSERT INTO pages VALUES (3, 1, 7, 'How to', 'x', 2, 1, 1, 5, 6), (8, 1, NULL, 'C++', 'cpp', 1, 1, 1, 5, 6);
		INSERT INTO page_revisions VALUES (3, 1, 'How', 'w', 1, 5), (3, 2, 'How to', 'x', 1, 6), (7, 1, 'C', 'c', 1, 5);`); err != nil {
		t.Fatal(err)
	}
	db.Close()

	ctx := context.Background()
	for range 2 { // the second time there is nothing to do
		st, err := Open(file)
		if err != nil {
			t.Fatal(err)
		}
		p, err := st.PageByPath(ctx, 1, []string{"c", "how-to"})
		if err != nil || p.ID != 3 || p.Content != "x" || p.Version != 2 || p.UpdatedAt != 6 || p.Path != "/ops/c/how-to" {
			t.Fatalf("page = %+v, %v", p, err)
		}
		if p, err := st.PageByPath(ctx, 1, []string{"c-2"}); err != nil || p.Title != "C++" {
			t.Fatalf("page = %+v, %v", p, err)
		}
		if revs, err := st.ListRevisions(ctx, 3); err != nil || len(revs) != 2 {
			t.Fatalf("revisions = %v, %v", revs, err)
		}
		// The space stayed at the root, and its key is only taken there now.
		ada := &User{ID: 1, IsAdmin: true}
		sp, err := st.SpaceByKey(ctx, 0, "ops", ada)
		if err != nil || sp.ID != 1 || sp.Name != "Operations" || sp.Path != "/ops" || sp.Organization != nil {
			t.Fatalf("space = %+v, %v", sp, err)
		}
		if err := st.CreateSpace(ctx, &Space{Key: "OPS", Name: "x"}, 1); err != ErrKeyTaken {
			t.Fatal(err)
		}
		var fk int
		if err := st.db.QueryRow(`PRAGMA foreign_keys`).Scan(&fk); err != nil || fk != 1 {
			t.Fatalf("foreign keys = %d, %v", fk, err)
		}
		st.Close()
	}
}

// A database from before organizations: spaces are rebuilt, and what refers to
// them must survive.
func TestMigrateOrganizations(t *testing.T) {
	file := filepath.Join(t.TempDir(), "old.db")
	st, err := Open(file)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := st.db.Exec(`
		DROP TABLE spaces; DROP TABLE space_aliases; DROP TABLE organization_members; DROP TABLE organizations;
		CREATE TABLE spaces (id INTEGER PRIMARY KEY, key TEXT NOT NULL UNIQUE COLLATE NOCASE, name TEXT NOT NULL,
			description TEXT NOT NULL DEFAULT '', default_role TEXT NOT NULL DEFAULT '' CHECK (default_role IN ('', 'viewer', 'editor')),
			owner_id INTEGER UNIQUE REFERENCES users(id), created_at INTEGER NOT NULL);
		INSERT INTO users (id, username, email, display_name, password_hash, created_at) VALUES (1, 'ada', 'a@example.com', 'Ada', '', 0), (2, 'bob', 'b@example.com', 'Bob', '', 0);
		INSERT INTO spaces VALUES (4, 'OPS', 'Operations', 'Runs', 'viewer', NULL, 9), (5, '~ada', 'Ada', '', '', 1, 9);
		INSERT INTO space_permissions VALUES (4, 2, 'editor');
		INSERT INTO pages VALUES (3, 4, NULL, 'how-to', 'How to', 'x', 1, 1, 1, 5, 6);
		INSERT INTO page_aliases VALUES (4, 0, 'how', 3);
		INSERT INTO page_revisions VALUES (3, 1, 'How to', 'x', 1, 5);`); err != nil {
		t.Fatal(err)
	}
	st.Close()

	ctx := context.Background()
	if st, err = Open(file); err != nil {
		t.Fatal(err)
	}
	defer st.Close()
	sp, err := st.SpaceByKey(ctx, 0, "ops", &User{ID: 2})
	if err != nil || sp.ID != 4 || sp.Role != RoleEditor || sp.Description != "Runs" || sp.DefaultRole != RoleViewer || sp.CreatedAt != 9 || sp.Path != "/ops" {
		t.Fatalf("space = %+v, %v", sp, err)
	}
	if sp, err := st.SpaceByKey(ctx, 0, "~ada", &User{ID: 1}); err != nil || sp.Owner == nil || sp.Role != RoleAdmin {
		t.Fatalf("personal space = %+v, %v", sp, err)
	}
	if p, err := st.PageByPath(ctx, 4, []string{"how"}); err != nil || p.ID != 3 || p.Path != "/ops/how-to" {
		t.Fatalf("page = %+v, %v", p, err)
	}
	if revs, err := st.ListRevisions(ctx, 3); err != nil || len(revs) != 1 {
		t.Fatalf("revisions = %v, %v", revs, err)
	}
	// The rules between tables hold for the new table too.
	if err := st.DeleteSpace(ctx, 4); err != nil {
		t.Fatal(err)
	}
	if _, err := st.PageByID(ctx, 3); err != ErrNotFound {
		t.Fatalf("pages should go with their space: %v", err)
	}
}
