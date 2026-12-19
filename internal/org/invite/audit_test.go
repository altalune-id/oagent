package invite_test

import (
	"errors"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"altalune.id/oagent/internal/kernel/audit"
	"altalune.id/oagent/internal/org/member"
	"altalune.id/oagent/internal/testutil/fakes"
)

func (f *fixture) auditor() *fakes.Auditor {
	a := &fakes.Auditor{}
	f.svc.WithAuditor(a)
	return a
}

func inviteEvent(f *fixture, action, id, email, role string) audit.Event {
	detail := map[string]string{"email": email, "role": role, "role_name": member.Role(role).Label()}
	return audit.Event{OrgID: f.org, Action: action, TargetKind: "invite", TargetID: id, Detail: detail}
}

func TestInviteCreate_AuditsTheCustomRole(t *testing.T) {
	f, viewer, _ := newCustomFixture(t)
	a := f.auditor()
	c, err := f.svc.CreateWithRole(f.ctx, f.owner, f.org, "bob@x.io", member.RoleCustom, viewer)
	require.NoError(t, err)
	assert.Equal(t, audit.Event{OrgID: f.org, Action: "invite.sent", TargetKind: "invite", TargetID: c.Invite.PublicID,
		Detail: map[string]string{"email": "bob@x.io", "role": "custom", "role_name": "Viewer", "role_id": "pub-" + viewer.String()[:8]}}, a.Last())
}

func TestInviteCreate_Audits(t *testing.T) {
	f := newFixture(t)
	a := f.auditor()
	c := f.create("new@example.com", member.RoleAdmin)
	assert.Equal(t, inviteEvent(f, "invite.sent", c.Invite.PublicID, "new@example.com", "admin"), a.Last())

	draft, err := f.svc.Draft(f.ctx, f.owner, f.org, "draft@example.com")
	require.NoError(t, err)
	assert.Len(t, a.Events, 1, "a draft sends nothing")
	_, err = f.svc.ConfirmDraft(f.ctx, f.owner, f.org, draft.ID)
	require.NoError(t, err)
	assert.Equal(t, inviteEvent(f, "invite.sent", draft.PublicID, "draft@example.com", "member"), a.Last())
}

func TestResend_Audits(t *testing.T) {
	f := newFixture(t)
	c := f.create("again@example.com", member.RoleMember)
	a := f.auditor()
	_, err := f.svc.Resend(f.ctx, f.owner, f.org, c.Invite.ID)
	require.NoError(t, err)
	assert.Equal(t, inviteEvent(f, "invite.resent", c.Invite.PublicID, "again@example.com", "member"), a.Last())
}

func TestRevoke_Audits(t *testing.T) {
	f := newFixture(t)
	c := f.create("gone@example.com", member.RoleMember)
	a := f.auditor()
	require.NoError(t, f.svc.Revoke(f.ctx, f.owner, f.org, c.Invite.ID))
	assert.Equal(t, inviteEvent(f, "invite.revoked", c.Invite.PublicID, "gone@example.com", "member"), a.Last())
}

func TestInviteAudit_FailureFailsTheChange(t *testing.T) {
	f := newFixture(t)
	f.auditor().Err = errors.New("audit down")
	_, err := f.svc.Create(f.ctx, f.owner, f.org, "x@example.com", member.RoleMember)
	assert.True(t, isUnexpected(err), "got %v", err)
}
