package store

import (
	"context"
	"database/sql"
	"errors"
	"strings"
)

type User struct {
	ID          int64  `json:"id"`
	Username    string `json:"username"`
	Email       string `json:"email"`
	DisplayName string `json:"displayName"`
	JobTitle    string `json:"jobTitle"`
	Bio         string `json:"bio"`
	IsAdmin     bool   `json:"isAdmin"`
	IsActive    bool   `json:"isActive"`
	CreatedAt   int64  `json:"createdAt"`
	// Kaizenments they left, and how many of those someone else kaizepted.
	Kaizenments  int    `json:"kaizenments"`
	Kaizepted    int    `json:"kaizepted"`
	PasswordHash string `json:"-"`
}

// UserRef is the part of a user that any signed-in user may see.
type UserRef struct {
	ID          int64  `json:"id"`
	Username    string `json:"username"`
	DisplayName string `json:"displayName"`
}

// The kaizen numbers are counted from the comments, so they are always right,
// also after a comment, page or space is deleted.
const userCols = `u.id, u.username, u.email, u.display_name, u.job_title, u.bio,
	u.is_admin, u.is_active, u.created_at, u.password_hash,
	(SELECT COUNT(*) FROM comments c WHERE c.author_id = u.id AND c.kaizen),
	(SELECT COUNT(*) FROM comments c WHERE c.author_id = u.id AND c.kaizepted AND c.kaizepted_by <> u.id)`

func scanUser(row scanner) (*User, error) {
	var u User
	err := row.Scan(&u.ID, &u.Username, &u.Email, &u.DisplayName, &u.JobTitle, &u.Bio,
		&u.IsAdmin, &u.IsActive, &u.CreatedAt, &u.PasswordHash, &u.Kaizenments, &u.Kaizepted)
	if err != nil {
		return nil, mapErr(err)
	}
	return &u, nil
}

func (s *Store) HasUsers(ctx context.Context) (bool, error) {
	var ok bool
	err := s.db.QueryRowContext(ctx, `SELECT EXISTS (SELECT 1 FROM users)`).Scan(&ok)
	return ok, err
}

// Register is self-service sign-up. The very first account becomes the site
// administrator, and is allowed even when sign-up is disabled.
func (s *Store) Register(ctx context.Context, u *User, signupOpen bool) error {
	return s.tx(ctx, func(tx *sql.Tx) error {
		var hasUsers bool
		if err := tx.QueryRowContext(ctx, `SELECT EXISTS (SELECT 1 FROM users)`).Scan(&hasUsers); err != nil {
			return err
		}
		if hasUsers && !signupOpen {
			return ErrSignupClosed
		}
		u.IsAdmin = !hasUsers
		return insertUser(ctx, tx, u)
	})
}

func (s *Store) CreateUser(ctx context.Context, u *User) error {
	return s.tx(ctx, func(tx *sql.Tx) error { return insertUser(ctx, tx, u) })
}

// CreateUsers adds all of the users, or none if one of them can't be added.
func (s *Store) CreateUsers(ctx context.Context, users []*User) error {
	return s.tx(ctx, func(tx *sql.Tx) error {
		for _, u := range users {
			if err := insertUser(ctx, tx, u); err != nil {
				return err
			}
		}
		return nil
	})
}

// insertUser adds the user together with their personal space.
func insertUser(ctx context.Context, tx *sql.Tx, u *User) error {
	u.IsActive, u.CreatedAt = true, now()
	res, err := tx.ExecContext(ctx, `INSERT INTO users
		(username, email, display_name, job_title, password_hash, is_admin, created_at) VALUES (?, ?, ?, ?, ?, ?, ?)`,
		u.Username, u.Email, u.DisplayName, u.JobTitle, u.PasswordHash, u.IsAdmin, u.CreatedAt)
	if err != nil {
		return mapErr(err)
	}
	if u.ID, err = res.LastInsertId(); err != nil {
		return err
	}
	_, err = tx.ExecContext(ctx, `INSERT INTO spaces (key, name, owner_id, created_at) VALUES (?, ?, ?, ?)`,
		"~"+u.Username, u.DisplayName, u.ID, u.CreatedAt)
	return mapErr(err)
}

// UserByLogin finds a user by username or email.
func (s *Store) UserByLogin(ctx context.Context, login string) (*User, error) {
	return scanUser(s.db.QueryRowContext(ctx,
		`SELECT `+userCols+` FROM users u WHERE u.username = ? OR u.email = ?`, login, login))
}

func (s *Store) UserByUsername(ctx context.Context, name string) (*User, error) {
	return scanUser(s.db.QueryRowContext(ctx, `SELECT `+userCols+` FROM users u WHERE u.username = ?`, name))
}

func (s *Store) UserByID(ctx context.Context, id int64) (*User, error) {
	return scanUser(s.db.QueryRowContext(ctx, `SELECT `+userCols+` FROM users u WHERE u.id = ?`, id))
}

func (s *Store) ListUsers(ctx context.Context) ([]*User, error) {
	rows, err := s.db.QueryContext(ctx, `SELECT `+userCols+` FROM users u ORDER BY u.username`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []*User{}
	for rows.Next() {
		u, err := scanUser(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, u)
	}
	return out, rows.Err()
}

// SearchUsers matches active users by username or display name.
func (s *Store) SearchUsers(ctx context.Context, q string) ([]UserRef, error) {
	like := "%" + strings.NewReplacer(`\`, `\\`, `%`, `\%`, `_`, `\_`).Replace(q) + "%"
	rows, err := s.db.QueryContext(ctx, `SELECT id, username, display_name FROM users
		WHERE is_active AND (username LIKE ? ESCAPE '\' OR display_name LIKE ? ESCAPE '\')
		ORDER BY display_name LIMIT 10`, like, like)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []UserRef{}
	for rows.Next() {
		var u UserRef
		if err := rows.Scan(&u.ID, &u.Username, &u.DisplayName); err != nil {
			return nil, err
		}
		out = append(out, u)
	}
	return out, rows.Err()
}

func (s *Store) UpdateProfile(ctx context.Context, u *User) error {
	return s.tx(ctx, func(tx *sql.Tx) error {
		if _, err := tx.ExecContext(ctx, `DELETE FROM google_accounts
			WHERE user_id = ? AND NOT EXISTS (SELECT 1 FROM users WHERE id = ? AND email = ?)`, u.ID, u.ID, u.Email); err != nil {
			return err
		}
		return affected(tx.ExecContext(ctx,
			`UPDATE users SET display_name = ?, email = ?, job_title = ?, bio = ? WHERE id = ?`,
			u.DisplayName, u.Email, u.JobTitle, u.Bio, u.ID))
	})
}

// UserByGoogle finds the active user who logs in with a Google account. The
// first time, that is whoever has its email address; from then on the account is
// tied to the user, until their email or password changes (unlinkGoogle).
func (s *Store) UserByGoogle(ctx context.Context, subject, email string) (*User, error) {
	var u *User
	err := s.tx(ctx, func(tx *sql.Tx) error {
		var err error
		u, err = scanUser(tx.QueryRowContext(ctx, `SELECT `+userCols+`
			FROM google_accounts g JOIN users u ON u.id = g.user_id WHERE g.subject = ? AND u.is_active`, subject))
		if !errors.Is(err, ErrNotFound) {
			return err
		}
		// Someone tied to another Google account is not found here.
		if u, err = scanUser(tx.QueryRowContext(ctx, `SELECT `+userCols+` FROM users u WHERE u.email = ? AND u.is_active
			AND NOT EXISTS (SELECT 1 FROM google_accounts WHERE user_id = u.id OR subject = ?)`, email, subject)); err != nil {
			return err
		}
		_, err = tx.ExecContext(ctx, `INSERT INTO google_accounts (subject, user_id) VALUES (?, ?)`, subject, u.ID)
		return err
	})
	if err != nil {
		return nil, err
	}
	return u, nil
}

// unlinkGoogle makes the next Google login match by email again, so that a new
// email or password also locks out whoever could log in before.
func unlinkGoogle(ctx context.Context, tx *sql.Tx, userID int64) error {
	_, err := tx.ExecContext(ctx, `DELETE FROM google_accounts WHERE user_id = ?`, userID)
	return err
}

// SetPassword changes the password and signs out every session but keepToken.
func (s *Store) SetPassword(ctx context.Context, userID int64, hash, keepToken string) error {
	return s.tx(ctx, func(tx *sql.Tx) error {
		if err := affected(tx.ExecContext(ctx, `UPDATE users SET password_hash = ? WHERE id = ?`, hash, userID)); err != nil {
			return err
		}
		if err := unlinkGoogle(ctx, tx, userID); err != nil {
			return err
		}
		_, err := tx.ExecContext(ctx, `DELETE FROM sessions WHERE user_id = ? AND token_hash <> ?`, userID, hashToken(keepToken))
		return err
	})
}

// UpdateUser lets an administrator change any part of an account. edit modifies
// the loaded user, and everything it changed is saved in one transaction.
// Deactivating a user or setting a password ends all their sessions.
func (s *Store) UpdateUser(ctx context.Context, id int64, edit func(*User) error) (*User, error) {
	var u *User
	err := s.tx(ctx, func(tx *sql.Tx) error {
		var err error
		if u, err = scanUser(tx.QueryRowContext(ctx, `SELECT `+userCols+` FROM users u WHERE u.id = ?`, id)); err != nil {
			return err
		}
		old := *u
		if err := edit(u); err != nil {
			return err
		}
		if err := affected(tx.ExecContext(ctx, `UPDATE users SET username = ?, email = ?, display_name = ?,
			job_title = ?, bio = ?, password_hash = ?, is_admin = ?, is_active = ? WHERE id = ?`,
			u.Username, u.Email, u.DisplayName, u.JobTitle, u.Bio, u.PasswordHash, u.IsAdmin, u.IsActive, id)); err != nil {
			return err
		}
		if u.Username != old.Username {
			// The key of the personal space follows the username.
			if err := affected(tx.ExecContext(ctx, `UPDATE spaces SET key = ? WHERE owner_id = ?`, "~"+u.Username, id)); err != nil {
				return err
			}
		}
		var hasAdmin bool
		if err := tx.QueryRowContext(ctx,
			`SELECT EXISTS (SELECT 1 FROM users WHERE is_admin AND is_active)`).Scan(&hasAdmin); err != nil {
			return err
		}
		if !hasAdmin {
			return ErrLastAdmin
		}
		if u.Email != old.Email || u.PasswordHash != old.PasswordHash {
			if err := unlinkGoogle(ctx, tx, id); err != nil {
				return err
			}
		}
		if !u.IsActive || u.PasswordHash != old.PasswordHash {
			_, err = tx.ExecContext(ctx, `DELETE FROM sessions WHERE user_id = ?`, id)
		}
		return err
	})
	if err != nil {
		return nil, err
	}
	return u, nil
}
