package admin_test

import (
	"context"
	"errors"
	"strings"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"altalune.id/oagent/apperror"
	"altalune.id/oagent/internal/admin"
	"altalune.id/oagent/internal/kernel/limits"
	"altalune.id/oagent/internal/kernel/session"
	"altalune.id/oagent/internal/org"
	"altalune.id/oagent/internal/org/member"
	"altalune.id/oagent/internal/testutil/fakes"
	"altalune.id/oagent/mailer"
)

type fakeMemberships struct {
	byUser map[uuid.UUID][]*member.Membership
	byOrg  map[uuid.UUID][]member.Member
}

func (f fakeMemberships) ListByUser(_ context.Context, userID uuid.UUID) ([]*member.Membership, error) {
	return f.byUser[userID], nil
}

func (f fakeMemberships) List(_ context.Context, orgID uuid.UUID) ([]member.Member, error) {
	return f.byOrg[orgID], nil
}

type fakeOrgs map[uuid.UUID]*org.Org

func (f fakeOrgs) Get(_ context.Context, id uuid.UUID) (*org.Org, error) {
	if o, ok := f[id]; ok {
		return o, nil
	}
	return nil, &org.NotFoundError{}
}

type fakeMail struct {
	sent []mailer.Message
	err  error
}

func (f *fakeMail) Enqueue(_ context.Context, m mailer.Message) (uuid.UUID, error) {
	if f.err != nil {
		return uuid.Nil, f.err
	}
	f.sent = append(f.sent, m)
	return uuid.New(), nil
}

type ended struct {
	sid   string
	org   uuid.UUID
	cause string
}

type fakeEnder struct {
	sessions *session.MemoryStore
	calls    []ended
}

func (f *fakeEnder) EndSupport(ctx context.Context, sid string, seen *session.Support, cause string) (bool, error) {
	orgID := seen.OrgID
	f.calls = append(f.calls, ended{sid, orgID, cause})
	p, ok, err := f.sessions.LoadForUpdate(ctx, sid)
	if err != nil || !ok || p.Support == nil || p.Support.OrgID != orgID {
		return false, err
	}
	p.Support = nil
	return true, f.sessions.Update(ctx, sid, p)
}

type supportFixture struct {
	svc      *admin.Service
	audit    *fakes.Auditor
	sessions *session.MemoryStore
	ender    *fakeEnder
	mail     *fakeMail
	staff    session.Principal
	sys      uuid.UUID
	target   *org.Org
	other    *org.Org
}

const sid = "sid-staff"

func newSupportFixture(t *testing.T) *supportFixture {
	t.Helper()
	f := &supportFixture{audit: &fakes.Auditor{}, sessions: session.NewMemoryStore(), mail: &fakeMail{}, sys: uuid.New()}
	f.ender = &fakeEnder{sessions: f.sessions}
	var err error
	f.target, err = org.NewOrg("acme", "Acme  Inc", uuid.Nil)
	require.NoError(t, err)
	f.other, err = org.NewOrg("globex", "Globex", uuid.Nil)
	require.NoError(t, err)
	f.staff = session.Principal{Source: session.SourceOIDC, UserID: uuid.New(), Email: "staff@altalune.id", Staff: true, ActiveOrgID: f.sys}
	ms := fakeMemberships{
		byUser: map[uuid.UUID][]*member.Membership{f.staff.UserID: {{OrgID: f.sys, UserID: f.staff.UserID, Role: member.RoleOwner}}},
		byOrg: map[uuid.UUID][]member.Member{f.target.ID: {
			{Membership: member.Membership{Role: member.RoleOwner}, Email: "owner1@acme.test"},
			{Membership: member.Membership{Role: member.RoleAdmin}, Email: "admin@acme.test"},
			{Membership: member.Membership{Role: member.RoleOwner}, Email: "owner2@acme.test"},
		}},
	}
	r := refs{orgs: map[string]uuid.UUID{f.target.PublicID: f.target.ID, f.other.PublicID: f.other.ID}, users: map[string]uuid.UUID{}, projects: map[string]uuid.UUID{}}
	f.svc = admin.NewService(limits.NewService(newMemStore(), limits.Config{Cloud: true}), r).WithAuditor(f.audit, fakes.Transactor{}, systemOrg(f.sys)).WithSupport(admin.SupportDeps{
		Sessions: f.sessions, Ender: f.ender, Members: ms, Orgs: fakeOrgs{f.target.ID: f.target, f.other.ID: f.other, f.sys: {ID: f.sys, Name: "System", IsSystem: true}},
		Mail: f.mail, From: "noreply@oagent.test",
	})
	require.NoError(t, f.sessions.Save(context.Background(), sid, f.staff, time.Now().Add(time.Hour)))
	return f
}

func (f *supportFixture) stored(t *testing.T) session.Principal {
	t.Helper()
	p, ok, err := f.sessions.Load(context.Background(), sid)
	require.NoError(t, err)
	require.True(t, ok)
	return p
}

func code(t *testing.T, err error) (apperror.Code, string) {
	t.Helper()
	ae, ok := apperror.AsAppError(err)
	require.True(t, ok, "got %v", err)
	return ae.Code(), ae.Meta()["reason"]
}

func TestStartSupport_AuditsAndMailsOwners(t *testing.T) {
	f := newSupportFixture(t)
	before := time.Now()
	sup, err := f.svc.StartSupport(context.Background(), sid, f.staff, f.target.ID, "  ticket 42  ")
	require.NoError(t, err)
	assert.Equal(t, f.target.ID, sup.OrgID)
	assert.Equal(t, "ticket 42", sup.Reason)
	assert.Equal(t, session.SupportRead, sup.Mode)
	assert.WithinDuration(t, before.Add(session.SupportTTL), sup.ExpiresAt, 5*time.Second)

	stored := f.stored(t)
	require.NotNil(t, stored.Support)
	assert.Equal(t, *sup, *stored.Support)

	require.Len(t, f.audit.Events, 1)
	e := f.audit.Events[0]
	assert.Equal(t, "support.entered", e.Action)
	assert.Equal(t, f.target.ID, e.OrgID)
	assert.Equal(t, f.target.ID, f.audit.Orgs[0].OrgID, "scoped to the target org")
	assert.Equal(t, "org", e.TargetKind)
	assert.Equal(t, f.target.PublicID, e.TargetID)
	assert.Equal(t, "ticket 42", e.Reason)
	assert.Equal(t, "read", e.Detail["mode"])
	assert.NotEmpty(t, e.Detail["expires_at"])
	assert.NotNil(t, f.audit.Actors[0].Support, "recorded as staff")
	assert.Equal(t, f.staff.UserID, f.audit.Actors[0].UserID)

	require.Len(t, f.mail.sent, 2, "one email per owner")
	to := []string{f.mail.sent[0].To, f.mail.sent[1].To}
	assert.ElementsMatch(t, []string{"owner1@acme.test", "owner2@acme.test"}, to)
	m := f.mail.sent[0]
	assert.Equal(t, "noreply@oagent.test", m.From)
	assert.Contains(t, m.Subject, "Acme Inc")
	for _, body := range []string{m.TextBody, m.HTMLBody} {
		assert.Contains(t, body, "staff@altalune.id")
		assert.Contains(t, body, "ticket 42")
		assert.Contains(t, body, "read-only")
	}
}

func TestStartSupport_RefusesOwnOrg(t *testing.T) {
	f := newSupportFixture(t)
	_, err := f.svc.StartSupport(context.Background(), sid, f.staff, f.sys, "why")
	c, reason := code(t, err)
	assert.Equal(t, apperror.CodeSupportNotAllowed, c)
	assert.Equal(t, "member", reason)
	assert.Empty(t, f.audit.Events)
	assert.Nil(t, f.stored(t).Support)
}

func TestStartSupport_UnknownOrgIsNotFound(t *testing.T) {
	f := newSupportFixture(t)
	_, err := f.svc.StartSupport(context.Background(), sid, f.staff, uuid.New(), "why")
	assert.True(t, org.IsNotFoundError(err), "got %v", err)
	assert.Empty(t, f.audit.Events)
}

func TestStartSupport_BlankReasonIsGEN004(t *testing.T) {
	f := newSupportFixture(t)
	for _, reason := range []string{"", "   "} {
		_, err := f.svc.StartSupport(context.Background(), sid, f.staff, f.target.ID, reason)
		c, _ := code(t, err)
		assert.Equal(t, apperror.CodeValidation, c)
	}
	_, err := f.svc.StartSupport(context.Background(), sid, f.staff, f.target.ID, strings.Repeat("x", 501))
	c, _ := code(t, err)
	assert.Equal(t, apperror.CodeValidation, c, "the proto limit holds in the service too")
	assert.Empty(t, f.audit.Events)
}

func TestStartSupport_ReplacesLiveSession(t *testing.T) {
	f := newSupportFixture(t)
	ctx := context.Background()
	first, err := f.svc.StartSupport(ctx, sid, f.staff, f.other.ID, "first")
	require.NoError(t, err)
	visiting := f.staff
	visiting.Support = first

	_, err = f.svc.StartSupport(ctx, sid, visiting, f.target.ID, "second")
	require.NoError(t, err)
	require.Len(t, f.ender.calls, 1)
	assert.Equal(t, ended{sid, f.other.ID, "replaced"}, f.ender.calls[0])
	require.Len(t, f.audit.Events, 2)
	assert.Equal(t, "support.entered", f.audit.Events[1].Action)
	assert.Equal(t, f.target.ID, f.audit.Orgs[1].OrgID)
	assert.Equal(t, f.target.ID, f.stored(t).Support.OrgID)
}

func TestStartSupport_FailedMailChangesNothing(t *testing.T) {
	f := newSupportFixture(t)
	f.mail.err = errors.New("queue down")
	_, err := f.svc.StartSupport(context.Background(), sid, f.staff, f.target.ID, "why")
	require.ErrorIs(t, err, f.mail.err)
}

func TestRenewSupport_NeedsLive(t *testing.T) {
	f := newSupportFixture(t)
	ctx := context.Background()
	_, err := f.svc.RenewSupport(ctx, sid, f.staff, "more")
	c, _ := code(t, err)
	assert.Equal(t, apperror.CodeSupportExpired, c)

	expired := f.staff
	expired.Support = &session.Support{OrgID: f.target.ID, Mode: session.SupportRead, ExpiresAt: time.Now().Add(-time.Minute)}
	_, err = f.svc.RenewSupport(ctx, sid, expired, "more")
	c, _ = code(t, err)
	assert.Equal(t, apperror.CodeSupportExpired, c)
	assert.Empty(t, f.audit.Events)
}

func TestRenewSupport_NewReasonAndExpiry(t *testing.T) {
	f := newSupportFixture(t)
	ctx := context.Background()
	sup, err := f.svc.StartSupport(ctx, sid, f.staff, f.target.ID, "first")
	require.NoError(t, err)
	sup.ExpiresAt = time.Now().Add(time.Minute)
	stored := f.stored(t)
	stored.Support = sup
	require.NoError(t, f.sessions.Update(ctx, sid, stored))
	visiting := f.staff
	visiting.Support = sup

	renewed, err := f.svc.RenewSupport(ctx, sid, visiting, "  second  ")
	require.NoError(t, err)
	assert.Equal(t, "second", renewed.Reason)
	assert.WithinDuration(t, time.Now().Add(session.SupportTTL), renewed.ExpiresAt, 5*time.Second)
	assert.Equal(t, "second", f.stored(t).Support.Reason)
	e := f.audit.Last()
	assert.Equal(t, "support.renewed", e.Action)
	assert.Equal(t, "second", e.Reason)
	assert.Equal(t, f.target.ID, e.OrgID)

	_, err = f.svc.RenewSupport(ctx, sid, visiting, " ")
	c, _ := code(t, err)
	assert.Equal(t, apperror.CodeValidation, c)
}

func TestExitSupport_Idempotent(t *testing.T) {
	f := newSupportFixture(t)
	ctx := context.Background()
	require.NoError(t, f.svc.ExitSupport(ctx, sid, f.staff), "no session is fine")
	assert.Empty(t, f.ender.calls)

	sup, err := f.svc.StartSupport(ctx, sid, f.staff, f.target.ID, "why")
	require.NoError(t, err)
	visiting := f.staff
	visiting.Support = sup
	require.NoError(t, f.svc.ExitSupport(ctx, sid, visiting))
	require.NoError(t, f.svc.ExitSupport(ctx, sid, visiting))
	assert.Equal(t, []ended{{sid, f.target.ID, "exit"}, {sid, f.target.ID, "exit"}}, f.ender.calls, "the ender writes once")
	assert.Nil(t, f.stored(t).Support)
}

func TestStartSupport_SecondTabIsRefused(t *testing.T) {
	f := newSupportFixture(t)
	ctx := context.Background()
	_, err := f.svc.StartSupport(ctx, sid, f.staff, f.other.ID, "first tab")
	require.NoError(t, err)

	_, err = f.svc.StartSupport(ctx, sid, f.staff, f.target.ID, "second tab, read before the first started")
	c, _ := code(t, err)
	assert.Equal(t, apperror.CodeSupportExpired, c)
	assert.Len(t, f.audit.Events, 1, "no second support.entered without an exit")
	assert.Equal(t, f.other.ID, f.stored(t).Support.OrgID)
}
