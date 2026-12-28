package store

import (
	"context"
	"database/sql"
	"strings"
)

// OrgRole is what a user is in an organization. A guest is not a member, but
// has been given access to a space in it.
type OrgRole string

const (
	OrgNone   OrgRole = ""
	OrgGuest  OrgRole = "guest"
	OrgMember OrgRole = "member" // gets the default role of its spaces
	OrgAdmin  OrgRole = "admin"  // administers the organization and all its spaces
)

type OrgRef struct {
	ID   int64  `json:"-"`
	Key  string `json:"key"`
	Name string `json:"name"`
}

type Organization struct {
	ID          int64   `json:"id"`
	Key         string  `json:"key"`
	Path        string  `json:"path"`
	Name        string  `json:"name"`
	Description string  `json:"description"`
	Role        OrgRole `json:"role"` // the requesting user's role
	CreatedAt   int64   `json:"createdAt"`
}

func (o *Organization) Ref() *OrgRef { return &OrgRef{o.ID, o.Key, o.Name} }

const orgQuery = `SELECT o.id, o.key, o.name, o.description, o.created_at, COALESCE(m.role, '')
	FROM organizations o
	LEFT JOIN organization_members m ON m.org_id = o.id AND m.user_id = ?1 `

func scanOrg(row scanner, u *User) (*Organization, error) {
	var o Organization
	if err := row.Scan(&o.ID, &o.Key, &o.Name, &o.Description, &o.CreatedAt, &o.Role); err != nil {
		return nil, mapErr(err)
	}
	o.Path = "/" + strings.ToLower(o.Key)
	if u.IsAdmin {
		o.Role = OrgAdmin
	}
	return &o, nil
}

// ListOrganizations returns the organizations u can see. spaces are the ones u
// can see, as they can make u a guest.
func (s *Store) ListOrganizations(ctx context.Context, u *User, spaces []*Space) ([]*Organization, error) {
	guest := map[int64]bool{}
	for _, sp := range spaces {
		if sp.Organization != nil {
			guest[sp.Organization.ID] = true
		}
	}
	rows, err := s.db.QueryContext(ctx, orgQuery+`ORDER BY o.name COLLATE NOCASE`, u.ID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []*Organization{}
	for rows.Next() {
		o, err := scanOrg(rows, u)
		if err != nil {
			return nil, err
		}
		if o.Role == OrgNone && guest[o.ID] {
			o.Role = OrgGuest
		}
		if o.Role != OrgNone {
			out = append(out, o)
		}
	}
	return out, rows.Err()
}

// OrganizationByKey does not tell guests from strangers: both have OrgNone.
func (s *Store) OrganizationByKey(ctx context.Context, key string, u *User) (*Organization, error) {
	return scanOrg(s.db.QueryRowContext(ctx, orgQuery+`WHERE o.key = ?2`, u.ID, key), u)
}

// CreateOrganization makes its creator the first administrator.
func (s *Store) CreateOrganization(ctx context.Context, o *Organization, creatorID int64) error {
	return s.tx(ctx, func(tx *sql.Tx) error {
		if err := keyFree(tx.QueryRowContext(ctx, `SELECT EXISTS (SELECT 1 FROM spaces WHERE org_id IS NULL AND key = ?)`, o.Key)); err != nil {
			return err
		}
		o.CreatedAt = now()
		res, err := tx.ExecContext(ctx, `INSERT INTO organizations (key, name, description, created_at) VALUES (?, ?, ?, ?)`,
			o.Key, o.Name, o.Description, o.CreatedAt)
		if err != nil {
			return mapErr(err)
		}
		if o.ID, err = res.LastInsertId(); err != nil {
			return err
		}
		o.Path, o.Role = "/"+strings.ToLower(o.Key), OrgAdmin
		_, err = tx.ExecContext(ctx, `INSERT INTO organization_members (org_id, user_id, role) VALUES (?, ?, ?)`, o.ID, creatorID, OrgAdmin)
		return err
	})
}

func (s *Store) UpdateOrganization(ctx context.Context, o *Organization) error {
	return affected(s.db.ExecContext(ctx, `UPDATE organizations SET name = ?, description = ? WHERE id = ?`, o.Name, o.Description, o.ID))
}

// DeleteOrganization only removes an organization without spaces, so it never
// takes pages with it.
func (s *Store) DeleteOrganization(ctx context.Context, id int64) error {
	return s.tx(ctx, func(tx *sql.Tx) error {
		var used bool
		if err := tx.QueryRowContext(ctx, `SELECT EXISTS (SELECT 1 FROM spaces WHERE org_id = ?)`, id).Scan(&used); err != nil {
			return err
		}
		if used {
			return ErrOrgNotEmpty
		}
		// SQLite may give a later organization this ID.
		if _, err := tx.ExecContext(ctx, `DELETE FROM space_aliases WHERE org_id = ?`, id); err != nil {
			return err
		}
		return affected(tx.ExecContext(ctx, `DELETE FROM organizations WHERE id = ?`, id))
	})
}

type OrgMembership struct {
	User UserRef `json:"user"`
	Role OrgRole `json:"role"`
}

func (s *Store) ListMembers(ctx context.Context, orgID int64) ([]OrgMembership, error) {
	rows, err := s.db.QueryContext(ctx, `SELECT u.id, u.username, u.display_name, m.role
		FROM organization_members m JOIN users u ON u.id = m.user_id
		WHERE m.org_id = ? ORDER BY u.display_name COLLATE NOCASE`, orgID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []OrgMembership{}
	for rows.Next() {
		var m OrgMembership
		if err := rows.Scan(&m.User.ID, &m.User.Username, &m.User.DisplayName, &m.Role); err != nil {
			return nil, err
		}
		out = append(out, m)
	}
	return out, rows.Err()
}

// SetMember adds an active user to an organization, or changes their role.
func (s *Store) SetMember(ctx context.Context, orgID, userID int64, role OrgRole) error {
	return affected(s.db.ExecContext(ctx, `INSERT INTO organization_members (org_id, user_id, role)
		SELECT ?, id, ? FROM users WHERE id = ? AND is_active
		ON CONFLICT (org_id, user_id) DO UPDATE SET role = excluded.role`, orgID, role, userID))
}

// RemoveMember leaves the user's own grants in single spaces as they are.
func (s *Store) RemoveMember(ctx context.Context, orgID, userID int64) error {
	return affected(s.db.ExecContext(ctx, `DELETE FROM organization_members WHERE org_id = ? AND user_id = ?`, orgID, userID))
}
