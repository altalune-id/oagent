package member_test

import (
	"context"
	"maps"
	"testing"

	"github.com/google/uuid"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"altalune.id/oagent/internal/kernel/audit"
	"altalune.id/oagent/internal/org/member"
	"altalune.id/oagent/internal/testutil/fakes"
	"altalune.id/oagent/scope"
)

type bookRole struct {
	org   uuid.UUID
	name  string
	perms []string
}

type roleBook map[uuid.UUID]bookRole

func (b roleBook) Role(_ context.Context, orgID, roleID uuid.UUID) (member.CustomRole, error) {
	r, ok := b[roleID]
	if !ok || r.org != orgID {
		return member.CustomRole{}, &member.NotFoundError{}
	}
	return member.CustomRole{PublicID: "pub-" + roleID.String()[:8], Name: r.name, Permissions: r.perms}, nil
}

func (b roleBook) HoldRole(ctx context.Context, orgID, roleID uuid.UUID) (member.CustomRole, error) {
	return b.Role(ctx, orgID, roleID)
}

func newGrantFixture(t *testing.T) (*orgFixture, roleBook) {
	f := newOrgFixture(t)
	book := roleBook{}
	f.svc.WithRoles(book)
	return f, book
}

func TestPermissionsOf_BuiltinAndCustom(t *testing.T) {
	f, book := newGrantFixture(t)
	viewer := uuid.New()
	book[viewer] = bookRole{org: f.org, name: "Viewer", perms: []string{scope.AgentRead}}

	perms, err := f.svc.PermissionsOf(f.ctx, &member.Membership{OrgID: f.org, Role: member.RoleAdmin})
	require.NoError(t, err)
	assert.Equal(t, member.BuiltinPermissions(member.RoleAdmin), perms)

	perms, err = f.svc.PermissionsOf(f.ctx, &member.Membership{OrgID: f.org, Role: member.RoleCustom, RoleID: viewer})
	require.NoError(t, err)
	assert.Equal(t, []string{scope.AgentRead}, perms)

	_, err = f.svc.PermissionsOf(f.ctx, &member.Membership{OrgID: uuid.New(), Role: member.RoleCustom, RoleID: viewer})
	assert.Error(t, err, "another org's role grants nothing")

	bare := newService(&fakes.MemberStore{})
	perms, err = bare.PermissionsOf(f.ctx, &member.Membership{OrgID: f.org, Role: member.RoleCustom, RoleID: viewer})
	require.NoError(t, err)
	assert.Empty(t, perms, "without the roles port a custom role grants nothing")
}

func TestDescribe_NamesTheRoleWithoutHoldingIt(t *testing.T) {
	f, book := newGrantFixture(t)
	viewer := uuid.New()
	book[viewer] = bookRole{org: f.org, name: "Viewer", perms: []string{scope.AgentRead}}
	g, err := f.svc.Describe(f.ctx, f.org, member.RoleCustom, viewer)
	require.NoError(t, err)
	assert.Equal(t, "Viewer", g.Name)
	g, err = f.svc.Describe(f.ctx, f.org, member.RoleAdmin, uuid.Nil)
	require.NoError(t, err)
	assert.Equal(t, "Admin", g.Name)
	_, err = f.svc.Describe(f.ctx, f.org, member.RoleCustom, uuid.New())
	assert.Error(t, err)
}

func TestPermissionsIn_ReadsTheMembership(t *testing.T) {
	f, book := newGrantFixture(t)
	viewer := uuid.New()
	book[viewer] = bookRole{org: f.org, name: "Viewer", perms: []string{scope.AgentRead}}
	owner := f.add(member.RoleOwner)
	target := f.add(member.RoleMember).UserID
	_, err := f.svc.SetGrant(f.ctx, owner, f.org, target, member.RoleCustom, viewer)
	require.NoError(t, err)

	perms, err := f.svc.PermissionsIn(f.ctx, f.org, target)
	require.NoError(t, err)
	assert.Equal(t, []string{scope.AgentRead}, perms)
	perms, err = f.svc.PermissionsIn(f.ctx, f.org, uuid.New())
	require.NoError(t, err)
	assert.Empty(t, perms, "a non-member holds nothing")
}

func TestSetGrant_Custom(t *testing.T) {
	f, book := newGrantFixture(t)
	a := &fakes.Auditor{}
	f.svc.WithDirectory(fakeDirectory{}).WithAuditor(a)
	viewer, wide := uuid.New(), uuid.New()
	book[viewer] = bookRole{org: f.org, name: "Viewer", perms: []string{scope.AgentRead}}
	book[wide] = bookRole{org: f.org, name: "Wide", perms: []string{scope.OrgWrite}}
	owner := f.add(member.RoleOwner)
	admin := f.add(member.RoleAdmin)
	target := f.add(member.RoleMember).UserID

	m, err := f.svc.SetGrant(f.ctx, owner, f.org, target, member.RoleCustom, viewer)
	require.NoError(t, err)
	assert.Equal(t, member.RoleCustom, m.Role)
	assert.Equal(t, viewer, m.RoleID)
	got, err := f.svc.Find(f.ctx, f.org, target)
	require.NoError(t, err)
	assert.Equal(t, viewer, got.RoleID)
	assert.Equal(t, audit.Event{OrgID: f.org, Action: "member.role_changed", TargetKind: "user", TargetID: pub(target),
		Detail: map[string]string{
			"email": mail(target), "from_role": "member", "to_role": "custom", "from_role_name": "Member", "to_role_name": "Viewer",
			"to_role_id": "pub-" + viewer.String()[:8],
		}}, a.Last())

	_, err = f.svc.SetGrant(f.ctx, admin, f.org, target, member.RoleCustom, wide)
	assert.True(t, member.IsRoleNotAllowedError(err), "an admin cannot grant org:write: %v", err)

	_, err = f.svc.SetGrant(f.ctx, owner, f.org, target, member.RoleCustom, uuid.Nil)
	assert.Error(t, err, "custom without a role id")
	_, err = f.svc.SetGrant(f.ctx, owner, f.org, target, member.RoleAdmin, viewer)
	assert.Error(t, err, "a built-in role with a role id")
	_, err = f.svc.SetGrant(f.ctx, owner, f.org, target, member.RoleCustom, uuid.New())
	assert.Error(t, err, "an unknown role")
	assert.False(t, isUnexpected(err), "an unknown role is the caller's error: %v", err)

	m, err = f.svc.SetGrant(f.ctx, owner, f.org, target, member.RoleMember, uuid.Nil)
	require.NoError(t, err)
	assert.Equal(t, uuid.Nil, m.RoleID, "back to a built-in role clears the role id")
}

func TestSetGrant_CustomActorUsesItsRole(t *testing.T) {
	f, book := newGrantFixture(t)
	lead := uuid.New()
	book[lead] = bookRole{org: f.org, name: "Lead", perms: []string{scope.MemberRead, scope.MemberWrite, scope.AgentRead}}
	viewer := uuid.New()
	book[viewer] = bookRole{org: f.org, name: "Viewer", perms: []string{scope.AgentRead}}
	owner := f.add(member.RoleOwner)
	leader := f.add(member.RoleMember)
	_, err := f.svc.SetGrant(f.ctx, owner, f.org, leader.UserID, member.RoleCustom, lead)
	require.NoError(t, err)
	target := f.add(member.RoleMember).UserID
	_, err = f.svc.SetGrant(f.ctx, owner, f.org, target, member.RoleCustom, viewer)
	require.NoError(t, err)

	_, err = f.svc.SetGrant(f.ctx, leader, f.org, target, member.RoleMember, uuid.Nil)
	assert.True(t, member.IsRoleNotAllowedError(err), "the lead lacks what member holds: %v", err)
	require.NoError(t, f.svc.Remove(f.ctx, leader, f.org, target), "the lead covers the viewer role")
}

func TestSetGrant_FullCustomRoleCannotTouchOwners(t *testing.T) {
	f, book := newGrantFixture(t)
	full := uuid.New()
	book[full] = bookRole{org: f.org, name: "Everything", perms: scope.Names()}
	owner := f.add(member.RoleOwner)
	second := f.add(member.RoleOwner)
	boss := f.add(member.RoleMember)
	_, err := f.svc.SetGrant(f.ctx, owner, f.org, boss.UserID, member.RoleCustom, full)
	require.NoError(t, err)
	target := f.add(member.RoleMember).UserID

	_, err = f.svc.SetGrant(f.ctx, boss, f.org, target, member.RoleOwner, uuid.Nil)
	assert.True(t, member.IsRoleNotAllowedError(err), "promote: %v", err)
	_, err = f.svc.SetGrant(f.ctx, boss, f.org, second.UserID, member.RoleMember, uuid.Nil)
	assert.True(t, member.IsRoleNotAllowedError(err), "demote: %v", err)
	assert.True(t, member.IsRoleNotAllowedError(f.svc.Remove(f.ctx, boss, f.org, second.UserID)), "remove")
	assert.Equal(t, member.RoleOwner, f.role(second.UserID))

	_, err = f.svc.SetGrant(f.ctx, owner, f.org, target, member.RoleOwner, uuid.Nil)
	require.NoError(t, err, "a built-in owner still can")
}

func TestCustomRoleHolders_AuditTheRole(t *testing.T) {
	f, book := newGrantFixture(t)
	a := &fakes.Auditor{}
	f.svc.WithDirectory(fakeDirectory{}).WithAuditor(a)
	viewer := uuid.New()
	book[viewer] = bookRole{org: f.org, name: "Viewer", perms: []string{scope.AgentRead}}
	owner := f.add(member.RoleOwner)
	want := func(action string, user uuid.UUID, extra map[string]string) audit.Event {
		detail := map[string]string{"email": mail(user), "role": "custom", "role_name": "Viewer", "role_id": "pub-" + viewer.String()[:8]}
		maps.Copy(detail, extra)
		return audit.Event{OrgID: f.org, Action: action, TargetKind: "user", TargetID: pub(user), Detail: detail}
	}

	joiner := uuid.New()
	_, err := f.svc.AddFromInvite(f.ctx, f.org, joiner, member.RoleCustom, viewer)
	require.NoError(t, err)
	assert.Equal(t, want("member.added", joiner, map[string]string{"via": "invite"}), a.Last())

	require.NoError(t, f.svc.Remove(f.ctx, owner, f.org, joiner))
	assert.Equal(t, want("member.removed", joiner, nil), a.Last())

	leaver := uuid.New()
	_, err = f.svc.AddFromInvite(f.ctx, f.org, leaver, member.RoleCustom, viewer)
	require.NoError(t, err)
	require.NoError(t, f.svc.Leave(f.ctx, f.org, leaver))
	assert.Equal(t, want("member.left", leaver, nil), a.Last())
}
