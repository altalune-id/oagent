package auth

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"altalune.id/oagent/internal/kernel/authz"
	"altalune.id/oagent/internal/kernel/session"
	"altalune.id/oagent/internal/org"
	"altalune.id/oagent/internal/org/member"
	"altalune.id/oagent/internal/project"
	"altalune.id/oagent/internal/testutil/fakes"
	"altalune.id/oagent/internal/user"
)

type supportFixture struct {
	*fixture
	audit    *fakes.Auditor
	ids      *fakes.PublicIDs
	targetID string
	staff    *user.User
	sys      *org.Org
	target   *org.Org
	first    *project.Project
}

func newSupportFixture(t *testing.T) *supportFixture {
	t.Helper()
	f := &supportFixture{fixture: newFixture(t, BasicCredentials{}), audit: &fakes.Auditor{}, ids: fakes.NewPublicIDs()}
	f.svc = f.svc.WithStaff(true).WithSupport(f.audit, f.ids)
	f.sys, f.target = f.addOrg(t, true), f.addOrg(t, false)
	f.addProject(f.sys)
	f.first = f.addProject(f.target)
	f.addProject(f.target)
	f.targetID = f.ids.Org(f.target.ID)
	f.staff = f.addUser(t, "staff@example.com", true)
	f.join(t, f.sys, f.staff, member.RoleOwner)
	return f
}

func (f *supportFixture) visiting(expires time.Time) session.Principal {
	p := principalOf(f.staff, time.Now())
	p.Support = &session.Support{OrgID: f.target.ID, Reason: "ticket 42", Mode: session.SupportRead, ExpiresAt: expires}
	return p
}

func (f *supportFixture) demote(t *testing.T) {
	t.Helper()
	f.members.byUser[f.staff.ID] = nil
	f.join(t, f.sys, f.staff, member.RoleMember)
}

func TestRefresh_LiveSupportScopesToTargetOrg(t *testing.T) {
	f := newSupportFixture(t)
	p, err := f.svc.Refresh(context.Background(), f.visiting(time.Now().Add(time.Hour)))
	require.NoError(t, err)
	assert.Equal(t, f.target.ID, p.ActiveOrgID)
	assert.Equal(t, f.first.ID, p.ActiveProjectID)
	assert.ElementsMatch(t, authz.SupportScopes(session.SupportRead), p.Scopes)
	assert.False(t, p.Operator)
	assert.True(t, p.Staff)
	require.NotNil(t, p.Support)
	assert.True(t, p.ReadOnly())
}

func TestRefresh_ExpiredSupportEnds(t *testing.T) {
	f := newSupportFixture(t)
	p, err := f.svc.Refresh(context.Background(), f.visiting(time.Now().Add(-time.Second)))
	require.NoError(t, err)
	assert.Nil(t, p.Support)
	assert.Equal(t, f.sys.ID, p.ActiveOrgID, "back in their own org")
	assert.Equal(t, member.BuiltinPermissions(member.RoleOwner), p.Scopes)
}

func TestRefresh_StaffLostEndsSupport(t *testing.T) {
	f := newSupportFixture(t)
	f.demote(t)
	p, err := f.svc.Refresh(context.Background(), f.visiting(time.Now().Add(time.Hour)))
	require.NoError(t, err)
	assert.Nil(t, p.Support)
	assert.False(t, p.Staff)
	assert.Equal(t, f.sys.ID, p.ActiveOrgID)
}

func TestRefreshSession_ExitedRowNamesStaff(t *testing.T) {
	for cause, setup := range map[string]func(f *supportFixture, t *testing.T) time.Time{
		"expired":       func(*supportFixture, *testing.T) time.Time { return time.Now().Add(-time.Second) },
		"staff_revoked": func(f *supportFixture, t *testing.T) time.Time { f.demote(t); return time.Now().Add(time.Hour) },
	} {
		t.Run(cause, func(t *testing.T) {
			f := newSupportFixture(t)
			ctx := context.Background()
			stored := f.visiting(setup(f, t))
			require.NoError(t, f.sessions.Save(ctx, "sid", stored, time.Now().Add(time.Hour)))

			p, err := f.svc.RefreshSession(ctx, "sid", stored)
			require.NoError(t, err)
			assert.Nil(t, p.Support)
			assert.Equal(t, f.sys.ID, p.ActiveOrgID)

			require.Len(t, f.audit.Events, 1)
			e := f.audit.Events[0]
			assert.Equal(t, "support.exited", e.Action)
			assert.Equal(t, f.target.ID, e.OrgID)
			assert.Equal(t, f.target.ID, f.audit.Orgs[0].OrgID, "scoped to the support org")
			assert.Equal(t, "org", e.TargetKind)
			assert.Equal(t, f.targetID, e.TargetID)
			assert.Equal(t, "ticket 42", e.Reason)
			assert.Equal(t, map[string]string{"cause": cause, "mode": "read"}, e.Detail)
			actor := f.audit.Actors[0]
			assert.Equal(t, f.staff.ID, actor.UserID)
			assert.Equal(t, f.staff.Email, actor.Email)
			assert.NotNil(t, actor.Support, "the actor is the stored staff user, recorded as staff")

			left, ok, err := f.sessions.Load(ctx, "sid")
			require.NoError(t, err)
			require.True(t, ok)
			assert.Nil(t, left.Support, "the stored session no longer carries support")

			_, err = f.svc.RefreshSession(ctx, "sid", stored)
			require.NoError(t, err)
			assert.Len(t, f.audit.Events, 1, "a second request after the end writes nothing")
		})
	}
}

func TestRefreshSession_LiveSupportWritesNothing(t *testing.T) {
	f := newSupportFixture(t)
	ctx := context.Background()
	stored := f.visiting(time.Now().Add(time.Hour))
	require.NoError(t, f.sessions.Save(ctx, "sid", stored, time.Now().Add(time.Hour)))
	p, err := f.svc.RefreshSession(ctx, "sid", stored)
	require.NoError(t, err)
	assert.Equal(t, f.target.ID, p.ActiveOrgID)
	assert.Empty(t, f.audit.Events)
}

func TestRefreshPerson_StaffNeverOperator(t *testing.T) {
	f := newSupportFixture(t)
	p, err := f.svc.Refresh(context.Background(), principalOf(f.staff, time.Now()))
	require.NoError(t, err)
	assert.True(t, p.Staff)
	assert.False(t, p.Operator, "outside support staff is a normal member")
	assert.Equal(t, f.sys.ID, p.ActiveOrgID)
}

func TestRefreshToken_IgnoresSupport(t *testing.T) {
	f := newSupportFixture(t)
	p := f.visiting(time.Now().Add(time.Hour))
	p.Source, p.TokenScopes = session.SourceToken, []string{"org:read"}
	got, err := f.svc.Refresh(context.Background(), p)
	require.NoError(t, err)
	assert.Equal(t, f.sys.ID, got.ActiveOrgID)
	assert.Nil(t, got.Support)
	assert.False(t, got.Staff)
	assert.NotContains(t, got.Orgs, f.target.ID)
}

func TestRefreshSession_StaleRequestKeepsRenewedVisit(t *testing.T) {
	f := newSupportFixture(t)
	ctx := context.Background()
	stale := f.visiting(time.Now().Add(-time.Second))
	renewed := stale
	renewed.Support = &session.Support{OrgID: f.target.ID, Reason: "renewed", Mode: session.SupportRead, ExpiresAt: time.Now().Add(time.Hour)}
	require.NoError(t, f.sessions.Save(ctx, "sid", renewed, time.Now().Add(time.Hour)))

	_, err := f.svc.RefreshSession(ctx, "sid", stale)
	require.NoError(t, err)
	assert.Empty(t, f.audit.Events, "a request read before the renewal does not end it")
	left, ok, err := f.sessions.Load(ctx, "sid")
	require.NoError(t, err)
	require.True(t, ok)
	require.NotNil(t, left.Support)
	assert.Equal(t, "renewed", left.Support.Reason)

	ended, err := f.svc.EndSupport(ctx, "sid", stale.Support, SupportExit)
	require.NoError(t, err)
	assert.True(t, ended, "an explicit exit ends whatever visit to that org is open")
}

func TestLogout_EndsSupportFirst(t *testing.T) {
	f := newSupportFixture(t)
	ctx := context.Background()
	require.NoError(t, f.sessions.Save(ctx, "sid", f.visiting(time.Now().Add(time.Hour)), time.Now().Add(time.Hour)))
	require.NoError(t, f.svc.Logout(ctx, "sid"))
	require.Len(t, f.audit.Events, 1)
	assert.Equal(t, "support.exited", f.audit.Events[0].Action)
	assert.Equal(t, SupportExit, f.audit.Events[0].Detail["cause"])
	_, ok, err := f.sessions.Load(ctx, "sid")
	require.NoError(t, err)
	assert.False(t, ok, "the session is gone")

	require.NoError(t, f.sessions.Save(ctx, "plain", principalOf(f.staff, time.Now()), time.Now().Add(time.Hour)))
	require.NoError(t, f.svc.Logout(ctx, "plain"))
	assert.Len(t, f.audit.Events, 1, "no visit, no exit row")
}

// SECURITY: signing out always kills the session, also when the visit cannot be recorded as exited.
func TestLogout_DeletesTheSessionWhenEndSupportFails(t *testing.T) {
	f := newSupportFixture(t)
	ctx := context.Background()
	require.NoError(t, f.sessions.Save(ctx, "sid", f.visiting(time.Now().Add(time.Hour)), time.Now().Add(time.Hour)))
	f.audit.Err = errors.New("audit down")
	require.Error(t, f.svc.Logout(ctx, "sid"))
	_, ok, err := f.sessions.Load(ctx, "sid")
	require.NoError(t, err)
	assert.False(t, ok)
}
