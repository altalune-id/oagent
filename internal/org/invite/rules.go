package invite

import (
	"github.com/google/uuid"

	"altalune.id/oagent/internal/kernel/authz"
	"altalune.id/oagent/internal/org/member"
	"altalune.id/oagent/scope"
)

// Authorize returns nil when a may invite someone with role, or renew, revoke or confirm an invite with role; it never touches storage.
func Authorize(a member.Actor, g member.Grant) error {
	if err := member.CheckGrant(g.Role, g.RoleID); err != nil {
		return err
	}
	if a.Operator && a.UserID == uuid.Nil {
		return nil
	}
	if g.Role == member.RoleOwner && !a.Owner {
		if !scope.Grants(a.Permissions, scope.MemberWrite) {
			return &authz.ForbiddenError{Permission: scope.MemberWrite}
		}
		return &member.RoleNotAllowedError{Role: string(g.Role), OwnerOnly: true}
	}
	if !scope.Grants(a.Permissions, scope.MemberWrite) {
		return &authz.ForbiddenError{Permission: scope.MemberWrite}
	}
	// SECURITY: no one grants more than they hold.
	if p := scope.Missing(a.Permissions, g.Permissions); p != "" {
		return &member.RoleNotAllowedError{Role: string(g.Role), Permission: p}
	}
	return nil
}
