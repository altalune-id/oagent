package member_test

import (
	"errors"
	"testing"

	"github.com/google/uuid"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"altalune.id/oagent/internal/kernel/audit"
	"altalune.id/oagent/internal/org/member"
	"altalune.id/oagent/internal/testutil/fakes"
)

func newAuditFixture(t *testing.T) (*orgFixture, *fakes.Auditor, member.Requester) {
	f := newOrgFixture(t)
	owner := f.add(member.RoleOwner)
	a := &fakes.Auditor{}
	f.svc.WithDirectory(fakeDirectory{}).WithAuditor(a)
	return f, a, owner
}

func pub(id uuid.UUID) string { return "pub-" + id.String()[:8] }

func mail(id uuid.UUID) string { return id.String()[:8] + "@example.com" }

func TestSetRole_Audits(t *testing.T) {
	f, a, owner := newAuditFixture(t)
	target := f.add(member.RoleMember).UserID
	_, err := f.svc.SetRole(f.ctx, owner, f.org, target, member.RoleAdmin)
	require.NoError(t, err)
	assert.Equal(t, audit.Event{OrgID: f.org, Action: "member.role_changed", TargetKind: "user", TargetID: pub(target),
		Detail: map[string]string{"email": mail(target), "from_role": "member", "to_role": "admin", "from_role_name": "Member", "to_role_name": "Admin"}}, a.Last())

	_, err = f.svc.SetRole(f.ctx, owner, f.org, target, member.RoleAdmin)
	require.NoError(t, err)
	assert.Len(t, a.Events, 1, "an unchanged role records nothing")
}

func TestRemove_Audits(t *testing.T) {
	f, a, owner := newAuditFixture(t)
	target := f.add(member.RoleMember).UserID
	require.NoError(t, f.svc.Remove(f.ctx, owner, f.org, target))
	assert.Equal(t, audit.Event{OrgID: f.org, Action: "member.removed", TargetKind: "user", TargetID: pub(target),
		Detail: map[string]string{"email": mail(target), "role": "member", "role_name": "Member"}}, a.Last())
}

func TestLeave_Audits(t *testing.T) {
	f, a, _ := newAuditFixture(t)
	target := f.add(member.RoleAdmin).UserID
	require.NoError(t, f.svc.Leave(f.ctx, f.org, target))
	assert.Equal(t, audit.Event{OrgID: f.org, Action: "member.left", TargetKind: "user", TargetID: pub(target),
		Detail: map[string]string{"email": mail(target), "role": "admin", "role_name": "Admin"}}, a.Last())
}

func TestAddExisting_Audits(t *testing.T) {
	f, a, owner := newAuditFixture(t)
	person := uuid.New()
	_, err := f.svc.AddExisting(f.ctx, owner, f.org, person, member.RoleMember)
	require.NoError(t, err)
	assert.Equal(t, audit.Event{OrgID: f.org, Action: "member.added", TargetKind: "user", TargetID: pub(person),
		Detail: map[string]string{"email": mail(person), "role": "member", "role_name": "Member"}}, a.Last())
}

func TestAccept_Audits(t *testing.T) {
	f, a, _ := newAuditFixture(t)
	person := uuid.New()
	added, err := f.svc.AddFromInvite(f.ctx, f.org, person, member.RoleAdmin, uuid.Nil)
	require.NoError(t, err)
	require.True(t, added)
	assert.Equal(t, audit.Event{OrgID: f.org, Action: "member.added", TargetKind: "user", TargetID: pub(person),
		Detail: map[string]string{"email": mail(person), "role": "admin", "role_name": "Admin", "via": "invite"}}, a.Last())

	added, err = f.svc.AddFromInvite(f.ctx, f.org, person, member.RoleAdmin, uuid.Nil)
	require.NoError(t, err)
	require.False(t, added)
	assert.Len(t, a.Events, 1, "a person already in the org records nothing")
}

func TestAudit_FailureFailsTheChange(t *testing.T) {
	f, a, owner := newAuditFixture(t)
	a.Err = errors.New("audit down")
	_, err := f.svc.AddExisting(f.ctx, owner, f.org, uuid.New(), member.RoleMember)
	assert.True(t, isUnexpected(err), "got %v", err)
}
