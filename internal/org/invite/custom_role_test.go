package invite_test

import (
	"context"
	"errors"
	"testing"

	"github.com/google/uuid"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"altalune.id/oagent/internal/org/invite"
	"altalune.id/oagent/internal/org/member"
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

func newCustomFixture(t *testing.T) (*fixture, uuid.UUID, uuid.UUID) {
	f := newFixture(t)
	viewer, wide := uuid.New(), uuid.New()
	f.members.WithRoles(roleBook{
		viewer: {org: f.org, name: "Viewer", perms: []string{scope.AgentRead}},
		wide:   {org: f.org, name: "Wide", perms: []string{scope.OrgWrite}},
	})
	return f, viewer, wide
}

func TestService_CreateWithCustomRole(t *testing.T) {
	f, viewer, wide := newCustomFixture(t)
	c, err := f.svc.CreateWithRole(f.ctx, f.admin, f.org, "bob@x.io", member.RoleCustom, viewer)
	require.NoError(t, err)
	assert.Equal(t, member.RoleCustom, c.Invite.Role)
	assert.Equal(t, viewer, c.Invite.RoleID)
	assert.Contains(t, f.mail.last().TextBody, "Viewer", "the email names the custom role")

	_, err = f.svc.CreateWithRole(f.ctx, f.admin, f.org, "carol@x.io", member.RoleCustom, wide)
	assert.True(t, member.IsRoleNotAllowedError(err), "an admin cannot invite with org:write: %v", err)
	_, err = f.svc.CreateWithRole(f.ctx, f.owner, f.org, "wide@x.io", member.RoleCustom, wide)
	require.NoError(t, err)
	_, err = f.svc.CreateWithRole(f.ctx, f.admin, f.org, "wide@x.io", member.RoleMember, uuid.Nil)
	assert.True(t, member.IsRoleNotAllowedError(err), "an admin cannot replace an invite holding org:write: %v", err)

	_, err = f.svc.CreateWithRole(f.ctx, f.owner, f.org, "dan@x.io", member.RoleCustom, uuid.Nil)
	assert.Error(t, err, "custom without a role id")
	_, err = f.svc.CreateWithRole(f.ctx, f.owner, f.org, "dan@x.io", member.RoleCustom, uuid.New())
	assert.Error(t, err, "an unknown role")
	assert.False(t, isUnexpected(err), "an unknown role is the caller's error: %v", err)
}

func TestService_AcceptCustomRoleJoinsWithIt(t *testing.T) {
	f, viewer, _ := newCustomFixture(t)
	c, err := f.svc.CreateWithRole(f.ctx, f.owner, f.org, "bob@x.io", member.RoleCustom, viewer)
	require.NoError(t, err)
	bob := f.newcomer("bob@x.io")
	got, err := f.svc.Accept(f.ctx, c.Invite.OrgID, c.Invite.ID, bob)
	require.NoError(t, err)
	assert.Equal(t, invite.Joined, got)
	m, err := f.members.Find(f.ctx, f.org, bob)
	require.NoError(t, err)
	assert.Equal(t, member.RoleCustom, m.Role)
	assert.Equal(t, viewer, m.RoleID)
}

func TestService_FullCustomRoleCannotInviteAnOwner(t *testing.T) {
	f := newFixture(t)
	full := uuid.New()
	f.members.WithRoles(roleBook{full: {org: f.org, name: "Everything", perms: scope.Names()}})
	_, err := f.members.SetGrant(f.ctx, f.owner, f.org, f.plain.UserID, member.RoleCustom, full)
	require.NoError(t, err)
	_, err = f.svc.Create(f.ctx, f.plain, f.org, "boss@x.io", member.RoleOwner)
	rn, ok := errors.AsType[*member.RoleNotAllowedError](err)
	require.True(t, ok, "got %v", err)
	assert.True(t, rn.OwnerOnly)
	_, err = f.svc.Create(f.ctx, f.owner, f.org, "boss@x.io", member.RoleOwner)
	require.NoError(t, err)
}
