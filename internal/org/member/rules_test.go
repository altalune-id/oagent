package member_test

import (
	"errors"
	"fmt"
	"testing"

	"github.com/google/uuid"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"altalune.id/oagent/internal/kernel/authz"
	"altalune.id/oagent/internal/org/member"
	"altalune.id/oagent/scope"
)

type outcome int

const (
	allowed outcome = iota
	roleNotAllowed
	selfChange
	forbidden
	invalidRole
)

func outcomeOf(err error) outcome {
	switch {
	case err == nil:
		return allowed
	case member.IsRoleNotAllowedError(err):
		return roleNotAllowed
	case member.IsSelfChangeError(err):
		return selfChange
	case member.IsInvalidRoleError(err):
		return invalidRole
	}
	if fe, ok := errors.AsType[*authz.ForbiddenError](err); ok && fe.Permission == scope.MemberWrite {
		return forbidden
	}
	return -1
}

func authorize(a member.Actor, target *member.Membership, to member.Role) error {
	if to == "" {
		return member.Authorize(a, target.UserID, member.Builtin(target.Role), nil)
	}
	g := member.Builtin(to)
	return member.Authorize(a, target.UserID, member.Builtin(target.Role), &g)
}

func TestAuthorize(t *testing.T) {
	roles := []member.Role{member.RoleOwner, member.RoleAdmin, member.RoleMember}
	targets := append(append([]member.Role{}, roles...), "")
	actors := map[string]member.Actor{
		"operator":   {Operator: true},
		"staff":      {UserID: uuid.New(), Permissions: member.BuiltinPermissions(member.RoleAdmin)},
		"owner":      {UserID: uuid.New(), Owner: true, Permissions: member.BuiltinPermissions(member.RoleOwner)},
		"admin":      {UserID: uuid.New(), Permissions: member.BuiltinPermissions(member.RoleAdmin)},
		"member":     {UserID: uuid.New(), Permissions: member.BuiltinPermissions(member.RoleMember)},
		"non-member": {UserID: uuid.New()},
	}
	want := func(actor string, from, to member.Role) outcome {
		switch actor {
		case "operator", "owner":
			return allowed
		case "admin", "staff":
			if from == member.RoleOwner || to == member.RoleOwner {
				return roleNotAllowed
			}
			return allowed
		default:
			return forbidden
		}
	}

	for name, a := range actors {
		for _, from := range roles {
			for _, to := range targets {
				t.Run(fmt.Sprintf("%s/%s->%q", name, from, to), func(t *testing.T) {
					target := &member.Membership{UserID: uuid.New(), Role: from}
					err := authorize(a, target, to)
					assert.Equal(t, want(name, from, to), outcomeOf(err), "got %v", err)
				})
			}
		}
	}

	for _, self := range roles {
		for _, to := range targets {
			for _, operator := range []bool{false, true} {
				t.Run(fmt.Sprintf("self %s->%q operator=%v", self, to, operator), func(t *testing.T) {
					a := member.Actor{UserID: uuid.New(), Operator: operator, Permissions: member.BuiltinPermissions(self)}
					err := authorize(a, &member.Membership{UserID: a.UserID, Role: self}, to)
					assert.Equal(t, selfChange, outcomeOf(err), "got %v", err)
				})
			}
		}
	}

	for name, a := range actors {
		t.Run(name+" invalid role", func(t *testing.T) {
			err := authorize(a, &member.Membership{UserID: uuid.New(), Role: member.RoleMember}, "root")
			assert.Equal(t, invalidRole, outcomeOf(err), "got %v", err)
		})
	}
}

func TestAuthorize_RoleNotAllowedNamesTheTargetRole(t *testing.T) {
	admin := member.Actor{UserID: uuid.New(), Permissions: member.BuiltinPermissions(member.RoleAdmin)}
	err := authorize(admin, &member.Membership{UserID: uuid.New(), Role: member.RoleOwner}, member.RoleAdmin)
	rn, ok := errors.AsType[*member.RoleNotAllowedError](err)
	assert.True(t, ok)
	assert.Equal(t, string(member.RoleAdmin), rn.Role)
}

// SECURITY: a narrow role may manage members only up to what it holds itself.
func TestAuthorize_CustomRoleSet(t *testing.T) {
	lead := member.Actor{UserID: uuid.New(), Permissions: []string{scope.MemberRead, scope.MemberWrite}}
	peer := &member.Membership{UserID: uuid.New()}
	assert.NoError(t, authorize(lead, peer, ""), "a person with no role yet (an add) is within reach")

	plain := &member.Membership{UserID: uuid.New(), Role: member.RoleMember}
	assert.True(t, member.IsRoleNotAllowedError(authorize(lead, plain, member.RoleMember)), "a member holds agent:*, the lead does not")
	assert.True(t, member.IsRoleNotAllowedError(authorize(lead, plain, "")), "the lead cannot remove someone who holds more")
	assert.True(t, member.IsRoleNotAllowedError(authorize(lead, peer, member.RoleMember)), "the lead cannot grant what it lacks")

	noWrite := member.Actor{UserID: uuid.New(), Permissions: []string{"agent:*", scope.MemberRead}}
	assert.True(t, authz.IsForbiddenError(authorize(noWrite, peer, "")))
}

// SECURITY: Operator skips the checks only for a non-person operator; a person flagged as operator stays capped by what they hold.
func TestAuthorize_OperatorPersonIsCapped(t *testing.T) {
	owner := &member.Membership{UserID: uuid.New(), Role: member.RoleOwner}
	admin := member.Actor{UserID: uuid.New(), Operator: true, Permissions: member.BuiltinPermissions(member.RoleAdmin)}
	assert.True(t, member.IsRoleNotAllowedError(authorize(admin, owner, member.RoleMember)))

	bare := member.Actor{UserID: uuid.New(), Operator: true}
	assert.True(t, authz.IsForbiddenError(authorize(bare, owner, member.RoleMember)))
}

func TestIsStaff_OwnerOrAdminOfSystemOrgOnly(t *testing.T) {
	sys, other := uuid.New(), uuid.New()
	in := func(org uuid.UUID, role member.Role) []*member.Membership {
		return []*member.Membership{{OrgID: org, UserID: uuid.New(), Role: role}}
	}
	assert.True(t, member.IsStaff(in(sys, member.RoleOwner), sys))
	assert.True(t, member.IsStaff(in(sys, member.RoleAdmin), sys))
	assert.False(t, member.IsStaff(in(sys, member.RoleMember), sys))
	assert.False(t, member.IsStaff(in(other, member.RoleOwner), sys), "owning another org is not enough")
	assert.False(t, member.IsStaff(in(sys, member.RoleOwner), uuid.Nil), "no system org, no staff")
	assert.False(t, member.IsStaff(nil, sys))
}

// SECURITY: a custom role is judged by its permissions, both the one a target holds and the one granted.
func TestAuthorize_CustomEscalationRefused(t *testing.T) {
	admin := member.Actor{UserID: uuid.New(), Permissions: member.BuiltinPermissions(member.RoleAdmin)}
	wide := member.Grant{Role: member.RoleCustom, RoleID: uuid.New(), Permissions: []string{scope.AgentRead, scope.OrgWrite}}
	narrow := member.Grant{Role: member.RoleCustom, RoleID: uuid.New(), Permissions: []string{scope.AgentRead}}
	plain := member.Builtin(member.RoleMember)

	assert.True(t, member.IsRoleNotAllowedError(member.Authorize(admin, uuid.New(), plain, &wide)), "granting org:write, which an admin lacks")
	assert.True(t, member.IsRoleNotAllowedError(member.Authorize(admin, uuid.New(), wide, &plain)), "changing someone who holds org:write")
	assert.True(t, member.IsRoleNotAllowedError(member.Authorize(admin, uuid.New(), wide, nil)), "removing someone who holds org:write")
	assert.NoError(t, member.Authorize(admin, uuid.New(), plain, &narrow))
	assert.NoError(t, member.Authorize(admin, uuid.New(), narrow, nil))

	noID := member.Grant{Role: member.RoleCustom, Permissions: []string{scope.AgentRead}}
	assert.Error(t, member.Authorize(admin, uuid.New(), plain, &noID), "custom needs its role id")
}

func TestIsStaff_CustomRoleNeverStaff(t *testing.T) {
	sys := uuid.New()
	ms := []*member.Membership{{OrgID: sys, UserID: uuid.New(), Role: member.RoleCustom, RoleID: uuid.New()}}
	assert.False(t, member.IsStaff(ms, sys))
}

// SECURITY: a custom role holding every permission is still no owner: owner powers need the built-in role.
func TestAuthorize_FullCustomRoleIsNoOwner(t *testing.T) {
	full := member.Actor{UserID: uuid.New(), Permissions: scope.Names()}
	owner := member.Builtin(member.RoleOwner)
	plain := member.Builtin(member.RoleMember)

	for name, err := range map[string]error{
		"promote to owner": member.Authorize(full, uuid.New(), plain, &owner),
		"demote an owner":  member.Authorize(full, uuid.New(), owner, &plain),
		"remove an owner":  member.Authorize(full, uuid.New(), owner, nil),
	} {
		rn, ok := errors.AsType[*member.RoleNotAllowedError](err)
		require.True(t, ok, "%s: got %v", name, err)
		assert.True(t, rn.OwnerOnly, name)
	}
	assert.NoError(t, member.Authorize(full, uuid.New(), plain, &member.Grant{Role: member.RoleAdmin, Permissions: member.BuiltinPermissions(member.RoleAdmin)}),
		"everything else is still judged by permissions")

	builtin := member.Actor{UserID: uuid.New(), Owner: true, Permissions: member.BuiltinPermissions(member.RoleOwner)}
	assert.NoError(t, member.Authorize(builtin, uuid.New(), plain, &owner))
	assert.NoError(t, member.Authorize(builtin, uuid.New(), owner, &plain))
	assert.NoError(t, member.Authorize(builtin, uuid.New(), owner, nil))
}
