// Package member models who belongs to an org and with which role.
package member

import (
	"database/sql"
	"time"

	"github.com/google/uuid"

	"altalune.id/oagent/apperror"
	"altalune.id/oagent/nanoid"
)

const publicIDLen = 21

// Role is a member's built-in role inside one org.
type Role string

// The built-in roles.
const (
	RoleOwner  Role = "owner"
	RoleAdmin  Role = "admin"
	RoleMember Role = "member"
	// RoleCustom names a membership or invite whose permissions come from a custom role.
	RoleCustom Role = "custom"
)

// IsValid reports whether r is a built-in role.
func (r Role) IsValid() bool { return r == RoleOwner || r == RoleAdmin || r == RoleMember }

// Label is r's display name in English.
func (r Role) Label() string {
	switch r {
	case RoleOwner:
		return "Owner"
	case RoleAdmin:
		return "Admin"
	case RoleMember:
		return "Member"
	}
	return string(r)
}

// Membership links one user to one org with a role.
type Membership struct {
	ID        uuid.UUID
	PublicID  string
	OrgID     uuid.UUID
	UserID    uuid.UUID
	Role      Role
	RoleID    uuid.UUID
	CreatedAt time.Time
}

// Grant is a role with the permissions it gives inside one org; RoleID names a custom role and Name is its display name.
type Grant struct {
	Role        Role
	RoleID      uuid.UUID
	PublicID    string
	Name        string
	Permissions []string
}

// Builtin returns the grant of the built-in role r.
func Builtin(r Role) Grant {
	return Grant{Role: r, Name: r.Label(), Permissions: BuiltinPermissions(r)}
}

// CheckGrant refuses an unknown role, a custom role without its id and a built-in role with one.
func CheckGrant(role Role, roleID uuid.UUID) error {
	switch {
	case role == RoleCustom && roleID == uuid.Nil:
		return apperror.Invalid("role_id", apperror.FieldRequired)
	case role == RoleCustom:
		return nil
	case !role.IsValid():
		return &InvalidRoleError{Role: string(role)}
	case roleID != uuid.Nil:
		return apperror.Invalid("role_id", apperror.FieldNotAllowed)
	}
	return nil
}

// New builds a Membership after validating its ids and role.
func New(orgID, userID uuid.UUID, role Role) (*Membership, error) {
	return NewHolding(orgID, userID, role, uuid.Nil)
}

// NewHolding builds a Membership with role, and roleID for a custom role, after validating them.
func NewHolding(orgID, userID uuid.UUID, role Role, roleID uuid.UUID) (*Membership, error) {
	if orgID == uuid.Nil {
		return nil, apperror.Invalid("organization_id", apperror.FieldRequired)
	}
	if userID == uuid.Nil {
		return nil, apperror.Invalid("user_id", apperror.FieldRequired)
	}
	if err := CheckGrant(role, roleID); err != nil {
		return nil, err
	}
	publicID, err := nanoid.New(publicIDLen)
	if err != nil {
		return nil, err
	}
	return &Membership{
		ID: uuid.New(), PublicID: publicID, OrgID: orgID, UserID: userID, Role: role, RoleID: roleID, CreatedAt: time.Now().UTC(),
	}, nil
}

type membershipRow struct {
	ID        uuid.UUID  `alias:"memberships.id"`
	PublicID  string     `alias:"memberships.public_id"`
	OrgID     uuid.UUID  `alias:"memberships.org_id"`
	UserID    uuid.UUID  `alias:"memberships.user_id"`
	Role      string     `alias:"memberships.role"`
	RoleID    *uuid.UUID `alias:"memberships.role_id"`
	CreatedAt time.Time  `alias:"memberships.created_at"`
}

func (r *membershipRow) toMembership() *Membership {
	m := &Membership{ID: r.ID, PublicID: r.PublicID, OrgID: r.OrgID, UserID: r.UserID, Role: Role(r.Role), CreatedAt: r.CreatedAt}
	if r.RoleID != nil {
		m.RoleID = *r.RoleID
	}
	return m
}

// Member is a membership with the person's email and name, as listed to the org.
type Member struct {
	Membership
	UserPublicID string
	Email        string
	Name         string
	RolePublicID string
	RoleName     string
}

type memberRow struct {
	Membership   membershipRow
	UserPublicID string         `alias:"users.public_id"`
	Email        string         `alias:"users.email"`
	Name         string         `alias:"users.name"`
	RolePublicID sql.NullString `alias:"roles.public_id"`
	RoleName     sql.NullString `alias:"roles.name"`
}
