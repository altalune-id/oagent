package member

import (
	"slices"

	"github.com/google/uuid"

	"altalune.id/oagent/internal/kernel/authz"
	"altalune.id/oagent/scope"
)

// Requester is who asks for a change before their permissions are known: a person, or a non-person operator (basic auth, the CLI).
type Requester struct {
	UserID   uuid.UUID
	Operator bool
}

// Actor is who asks for a change, resolved for one org: a person with the permissions they hold there, or a non-person operator.
type Actor struct {
	UserID      uuid.UUID
	Operator    bool
	Owner       bool
	Permissions []string
}

// IsStaff reports whether ms holds the built-in owner or admin role in the system org. SECURITY: no other role or org makes staff.
func IsStaff(ms []*Membership, systemOrgID uuid.UUID) bool {
	return systemOrgID != uuid.Nil && slices.ContainsFunc(ms, func(m *Membership) bool {
		return m.OrgID == systemOrgID && (m.Role == RoleOwner || m.Role == RoleAdmin)
	})
}

// Authorize returns nil when a may move userID from the grant target to the grant to (nil removes them); it never touches storage.
func Authorize(a Actor, userID uuid.UUID, target Grant, to *Grant) error {
	if to != nil {
		if err := CheckGrant(to.Role, to.RoleID); err != nil {
			return err
		}
	}
	if a.UserID != uuid.Nil && a.UserID == userID {
		return &SelfChangeError{}
	}
	if a.Operator && a.UserID == uuid.Nil {
		return nil
	}
	if !scope.Grants(a.Permissions, scope.MemberWrite) {
		return &authz.ForbiddenError{Permission: scope.MemberWrite}
	}
	// SECURITY: owner powers need the built-in owner role; a custom role holding every permission is still no owner.
	if (target.Role == RoleOwner || (to != nil && to.Role == RoleOwner)) && !a.Owner {
		return &RoleNotAllowedError{Role: roleOf(to), OwnerOnly: true}
	}
	// SECURITY: no one acts on, or grants, more than they hold.
	if p := scope.Missing(a.Permissions, target.Permissions); p != "" {
		return &RoleNotAllowedError{Role: roleOf(to), Permission: p}
	}
	if to == nil {
		return nil
	}
	if p := scope.Missing(a.Permissions, to.Permissions); p != "" {
		return &RoleNotAllowedError{Role: string(to.Role), Permission: p}
	}
	return nil
}

func roleOf(g *Grant) string {
	if g == nil {
		return ""
	}
	return string(g.Role)
}
