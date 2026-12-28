package store

import (
	"context"
	"database/sql"
)

// Role is a user's access level in a space. The zero value means no access.
type Role string

const (
	RoleNone   Role = ""
	RoleViewer Role = "viewer" // read pages
	RoleEditor Role = "editor" // create, edit and delete pages
	RoleAdmin  Role = "admin"  // editor + space settings and permissions
)

var roleRank = map[Role]int{RoleNone: 0, RoleViewer: 1, RoleEditor: 2, RoleAdmin: 3}

func (r Role) AtLeast(min Role) bool { return roleRank[r] >= roleRank[min] }

type Space struct {
	ID          int64    `json:"id"`
	Key         string   `json:"key"`
	Name        string   `json:"name"`
	Description string   `json:"description"`
	DefaultRole Role     `json:"defaultRole"`
	Owner       *UserRef `json:"owner"` // set only for personal spaces
	Role        Role     `json:"role"`  // the requesting user's effective role
	CreatedAt   int64    `json:"createdAt"`
}

// effectiveRole is the single place where space access is decided:
//   - the owner of a personal space administers it;
//   - site administrators administer every shared space, but get no special
//     access to other people's personal spaces;
//   - everyone else gets the higher of the space default and their own grant.
func effectiveRole(sp *Space, u *User, granted Role) Role {
	if sp.Owner != nil && sp.Owner.ID == u.ID {
		return RoleAdmin
	}
	if sp.Owner == nil && u.IsAdmin {
		return RoleAdmin
	}
	if granted.AtLeast(sp.DefaultRole) {
		return granted
	}
	return sp.DefaultRole
}

const spaceQuery = `SELECT sp.id, sp.key, sp.name, sp.description, sp.default_role, sp.created_at,
		o.id, o.username, o.display_name, COALESCE(p.role, '')
	FROM spaces sp
	LEFT JOIN users o ON o.id = sp.owner_id
	LEFT JOIN space_permissions p ON p.space_id = sp.id AND p.user_id = ? `

func scanSpace(row scanner, u *User) (*Space, error) {
	var (
		sp              Space
		ownerID         sql.NullInt64
		ownerName, disp sql.NullString
		granted         Role
	)
	if err := row.Scan(&sp.ID, &sp.Key, &sp.Name, &sp.Description, &sp.DefaultRole, &sp.CreatedAt,
		&ownerID, &ownerName, &disp, &granted); err != nil {
		return nil, mapErr(err)
	}
	if ownerID.Valid {
		sp.Owner = &UserRef{ownerID.Int64, ownerName.String, disp.String}
	}
	sp.Role = effectiveRole(&sp, u, granted)
	return &sp, nil
}

// ListSpaces returns the spaces u can see.
func (s *Store) ListSpaces(ctx context.Context, u *User) ([]*Space, error) {
	rows, err := s.db.QueryContext(ctx, spaceQuery+`ORDER BY sp.name COLLATE NOCASE`, u.ID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []*Space{}
	for rows.Next() {
		sp, err := scanSpace(rows, u)
		if err != nil {
			return nil, err
		}
		if sp.Role != RoleNone {
			out = append(out, sp)
		}
	}
	return out, rows.Err()
}

// SpaceByKey loads a space with u's role in it. The role may be RoleNone.
func (s *Store) SpaceByKey(ctx context.Context, key string, u *User) (*Space, error) {
	return scanSpace(s.db.QueryRowContext(ctx, spaceQuery+`WHERE sp.key = ?`, u.ID, key), u)
}

func (s *Store) SpaceByID(ctx context.Context, id int64, u *User) (*Space, error) {
	return scanSpace(s.db.QueryRowContext(ctx, spaceQuery+`WHERE sp.id = ?`, u.ID, id), u)
}

// CreateSpace adds a shared space and makes its creator a space admin.
func (s *Store) CreateSpace(ctx context.Context, sp *Space, creatorID int64) error {
	return s.tx(ctx, func(tx *sql.Tx) error {
		sp.CreatedAt = now()
		res, err := tx.ExecContext(ctx,
			`INSERT INTO spaces (key, name, description, default_role, created_at) VALUES (?, ?, ?, ?, ?)`,
			sp.Key, sp.Name, sp.Description, sp.DefaultRole, sp.CreatedAt)
		if err != nil {
			return mapErr(err)
		}
		if sp.ID, err = res.LastInsertId(); err != nil {
			return err
		}
		sp.Role = RoleAdmin
		_, err = tx.ExecContext(ctx, `INSERT INTO space_permissions (space_id, user_id, role) VALUES (?, ?, ?)`,
			sp.ID, creatorID, RoleAdmin)
		return err
	})
}

func (s *Store) UpdateSpace(ctx context.Context, sp *Space) error {
	return affected(s.db.ExecContext(ctx, `UPDATE spaces SET name = ?, description = ?, default_role = ? WHERE id = ?`,
		sp.Name, sp.Description, sp.DefaultRole, sp.ID))
}

// DeleteSpace removes a space; its pages, revisions and permissions cascade.
func (s *Store) DeleteSpace(ctx context.Context, id int64) error {
	return affected(s.db.ExecContext(ctx, `DELETE FROM spaces WHERE id = ?`, id))
}

type Permission struct {
	User UserRef `json:"user"`
	Role Role    `json:"role"`
}

func (s *Store) ListPermissions(ctx context.Context, spaceID int64) ([]Permission, error) {
	rows, err := s.db.QueryContext(ctx, `SELECT u.id, u.username, u.display_name, p.role
		FROM space_permissions p JOIN users u ON u.id = p.user_id
		WHERE p.space_id = ? ORDER BY u.display_name COLLATE NOCASE`, spaceID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []Permission{}
	for rows.Next() {
		var p Permission
		if err := rows.Scan(&p.User.ID, &p.User.Username, &p.User.DisplayName, &p.Role); err != nil {
			return nil, err
		}
		out = append(out, p)
	}
	return out, rows.Err()
}

// SetPermission grants a role to an active user, replacing any earlier grant.
func (s *Store) SetPermission(ctx context.Context, spaceID, userID int64, role Role) error {
	return affected(s.db.ExecContext(ctx, `INSERT INTO space_permissions (space_id, user_id, role)
		SELECT ?, id, ? FROM users WHERE id = ? AND is_active
		ON CONFLICT (space_id, user_id) DO UPDATE SET role = excluded.role`, spaceID, role, userID))
}

func (s *Store) RemovePermission(ctx context.Context, spaceID, userID int64) error {
	return affected(s.db.ExecContext(ctx,
		`DELETE FROM space_permissions WHERE space_id = ? AND user_id = ?`, spaceID, userID))
}
