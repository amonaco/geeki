// Package store holds Geeki's persistence layer (SQLite).
package store

import (
	"context"
	"database/sql"
	_ "embed"
	"errors"
	"fmt"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"time"

	_ "modernc.org/sqlite"
)

//go:embed schema.sql
var schema string

var (
	ErrNotFound        = errors.New("not found")
	ErrVersionConflict = errors.New("version conflict")
	ErrUsernameTaken   = errors.New("that username is already taken")
	ErrEmailTaken      = errors.New("that email is already in use")
	ErrKeyTaken        = errors.New("that key is already in use")
	ErrTitleTaken      = errors.New("a page with that title already exists here")
	ErrOrgNotEmpty     = errors.New("move or delete the spaces of this organization first")
	ErrBadParent       = errors.New("the parent page must be in the same space and cannot be the page itself or one of its descendants")
	ErrLastAdmin       = errors.New("there must be at least one active administrator")
	ErrSignupClosed    = errors.New("sign-up is disabled")
)

type Store struct{ db *sql.DB }

func Open(path string) (*Store, error) {
	if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
		return nil, err
	}
	// Immediate transactions take the write lock up front, so the
	// check-then-write sequences below are serialised.
	q := url.Values{
		"_txlock": {"immediate"},
		"_pragma": {"busy_timeout(5000)", "journal_mode(WAL)", "foreign_keys(1)"},
	}
	db, err := sql.Open("sqlite", "file:"+(&url.URL{Path: path}).EscapedPath()+"?"+q.Encode())
	if err != nil {
		return nil, err
	}
	if err := migrate(context.Background(), db); err != nil {
		db.Close()
		return nil, fmt.Errorf("upgrade database: %w", err)
	}
	if _, err := db.Exec(schema); err != nil {
		db.Close()
		return nil, fmt.Errorf("apply schema: %w", err)
	}
	return &Store{db}, nil
}

func (s *Store) Close() error { return s.db.Close() }

func (s *Store) tx(ctx context.Context, fn func(*sql.Tx) error) error {
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()
	if err := fn(tx); err != nil {
		return err
	}
	return tx.Commit()
}

type scanner interface{ Scan(...any) error }

func now() int64 { return time.Now().Unix() }

// mapErr turns driver errors into the package's sentinel errors.
func mapErr(err error) error {
	if err == nil {
		return nil
	}
	if errors.Is(err, sql.ErrNoRows) {
		return ErrNotFound
	}
	msg := err.Error()
	if strings.Contains(msg, "UNIQUE constraint failed") {
		switch {
		case strings.Contains(msg, "users.username"):
			return ErrUsernameTaken
		case strings.Contains(msg, "users.email"):
			return ErrEmailTaken
		case strings.Contains(msg, "spaces_key"), strings.Contains(msg, "organizations.key"):
			return ErrKeyTaken
		case strings.Contains(msg, "pages_slug"):
			return ErrTitleTaken
		}
	}
	return err
}

// affected reports ErrNotFound when a statement changed no rows.
func affected(res sql.Result, err error) error {
	if err != nil {
		return mapErr(err)
	}
	if n, err := res.RowsAffected(); err != nil {
		return err
	} else if n == 0 {
		return ErrNotFound
	}
	return nil
}
