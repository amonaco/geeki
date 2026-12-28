package store

import (
	"context"
	"database/sql"
	"errors"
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
	ID           int64    `json:"id"`
	Key          string   `json:"key"`
	Path         string   `json:"path"`
	Organization *OrgRef  `json:"organization"` // nil at the root
	Name         string   `json:"name"`
	Description  string   `json:"description"`
	DefaultRole  Role     `json:"defaultRole"`
	Owner        *UserRef `json:"owner"` // set only for personal spaces
	Role         Role     `json:"role"`  // the requesting user's effective role
	CreatedAt    int64    `json:"createdAt"`
}

// effectiveRole is the single place where space access is decided:
//   - the owner of a personal space administers it;
//   - site administrators administer every shared space, but get no special
//     access to other people's personal spaces;
//   - administrators of an organization administer every space in it;
//   - everyone else gets the higher of the space default and their own grant.
//     In an organization, the default is only for its members.
func effectiveRole(sp *Space, u *User, granted Role, inOrg OrgRole) Role {
	if sp.Owner != nil && sp.Owner.ID == u.ID {
		return RoleAdmin
	}
	if sp.Owner == nil && (u.IsAdmin || inOrg == OrgAdmin) {
		return RoleAdmin
	}
	if granted.AtLeast(sp.DefaultRole) || sp.Organization != nil && inOrg == OrgNone {
		return granted
	}
	return sp.DefaultRole
}

const spaceQuery = `SELECT sp.id, sp.key, sp.name, sp.description, sp.default_role, sp.created_at,
		o.id, o.username, o.display_name, COALESCE(p.role, ''),
		org.id, org.key, org.name, COALESCE(m.role, '')
	FROM spaces sp
	LEFT JOIN users o ON o.id = sp.owner_id
	LEFT JOIN organizations org ON org.id = sp.org_id
	LEFT JOIN organization_members m ON m.org_id = sp.org_id AND m.user_id = ?1
	LEFT JOIN space_permissions p ON p.space_id = sp.id AND p.user_id = ?1 `

func scanSpace(row scanner, u *User) (*Space, error) {
	var (
		sp              Space
		ownerID         sql.NullInt64
		ownerName, disp sql.NullString
		granted         Role
		orgID           sql.NullInt64
		orgKey, orgName sql.NullString
		inOrg           OrgRole
	)
	if err := row.Scan(&sp.ID, &sp.Key, &sp.Name, &sp.Description, &sp.DefaultRole, &sp.CreatedAt,
		&ownerID, &ownerName, &disp, &granted,
		&orgID, &orgKey, &orgName, &inOrg); err != nil {
		return nil, mapErr(err)
	}
	if ownerID.Valid {
		sp.Owner = &UserRef{ownerID.Int64, ownerName.String, disp.String}
	}
	if orgID.Valid {
		sp.Organization = &OrgRef{orgID.Int64, orgKey.String, orgName.String}
	}
	sp.Path = SpacePath(orgKey.String, sp.Key)
	sp.Role = effectiveRole(&sp, u, granted, inOrg)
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

// SpaceByKey loads a space with u's role in it, which may be RoleNone. orgID is
// 0 at the root. A space that has moved is also found where it used to be, so
// its Path may differ.
func (s *Store) SpaceByKey(ctx context.Context, orgID int64, key string, u *User) (*Space, error) {
	sp, err := scanSpace(s.db.QueryRowContext(ctx, spaceQuery+`WHERE COALESCE(sp.org_id, 0) = ?2 AND sp.key = ?3`, u.ID, orgID, key), u)
	if errors.Is(err, ErrNotFound) {
		return scanSpace(s.db.QueryRowContext(ctx, spaceQuery+`JOIN space_aliases a ON a.space_id = sp.id
			WHERE a.org_id = ?2 AND a.key = ?3`, u.ID, orgID, key), u)
	}
	return sp, err
}

func (s *Store) SpaceByID(ctx context.Context, id int64, u *User) (*Space, error) {
	return scanSpace(s.db.QueryRowContext(ctx, spaceQuery+`WHERE sp.id = ?2`, u.ID, id), u)
}

// orgID is how the space is stored: NULL at the root.
func (sp *Space) orgID() *int64 {
	if sp.Organization == nil {
		return nil
	}
	return &sp.Organization.ID
}

// CreateSpace adds a shared space, in sp.Organization if it is set, and makes
// its creator a space admin.
func (s *Store) CreateSpace(ctx context.Context, sp *Space, creatorID int64) error {
	return s.tx(ctx, func(tx *sql.Tx) error {
		if err := freeAtRoot(ctx, tx, sp); err != nil {
			return err
		}
		sp.CreatedAt = now()
		res, err := tx.ExecContext(ctx,
			`INSERT INTO spaces (org_id, key, name, description, default_role, created_at) VALUES (?, ?, ?, ?, ?, ?)`,
			sp.orgID(), sp.Key, sp.Name, sp.Description, sp.DefaultRole, sp.CreatedAt)
		if err != nil {
			return mapErr(err)
		}
		if sp.ID, err = res.LastInsertId(); err != nil {
			return err
		}
		sp.Role = RoleAdmin
		sp.setPath()
		_, err = tx.ExecContext(ctx, `INSERT INTO space_permissions (space_id, user_id, role) VALUES (?, ?, ?)`,
			sp.ID, creatorID, RoleAdmin)
		return err
	})
}

func (sp *Space) setPath() {
	org := ""
	if sp.Organization != nil {
		org = sp.Organization.Key
	}
	sp.Path = SpacePath(org, sp.Key)
}

// freeAtRoot makes sure that a space at the root is not hidden by an
// organization with the same key. An index covers the other spaces.
func freeAtRoot(ctx context.Context, tx *sql.Tx, sp *Space) error {
	if sp.Organization != nil {
		return nil
	}
	return keyFree(tx.QueryRowContext(ctx, `SELECT EXISTS (SELECT 1 FROM organizations WHERE key = ?)`, sp.Key))
}

func keyFree(row *sql.Row) error {
	var taken bool
	if err := row.Scan(&taken); err != nil {
		return err
	}
	if taken {
		return ErrKeyTaken
	}
	return nil
}

// UpdateSpace saves a space's details. If its organization changed, the space
// moves there with everything in it, and its old address becomes an alias.
func (s *Store) UpdateSpace(ctx context.Context, sp *Space) error {
	return s.tx(ctx, func(tx *sql.Tx) error {
		var old int64
		if err := tx.QueryRowContext(ctx, `SELECT COALESCE(org_id, 0) FROM spaces WHERE id = ?`, sp.ID).Scan(&old); err != nil {
			return mapErr(err)
		}
		if old != parentKey(sp.orgID()) {
			if err := freeAtRoot(ctx, tx, sp); err != nil {
				return err
			}
			if _, err := tx.ExecContext(ctx, `INSERT INTO space_aliases (org_id, key, space_id) VALUES (?, ?, ?)
				ON CONFLICT (org_id, key) DO UPDATE SET space_id = excluded.space_id`, old, sp.Key, sp.ID); err != nil {
				return err
			}
			sp.setPath()
		}
		return affected(tx.ExecContext(ctx, `UPDATE spaces SET org_id = ?, name = ?, description = ?, default_role = ? WHERE id = ?`,
			sp.orgID(), sp.Name, sp.Description, sp.DefaultRole, sp.ID))
	})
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
