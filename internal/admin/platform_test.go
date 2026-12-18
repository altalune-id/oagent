package admin_test

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"altalune.id/oagent/apperror"
	"altalune.id/oagent/internal/admin"
	"altalune.id/oagent/internal/kernel/audit"
	"altalune.id/oagent/internal/kernel/limits"
	"altalune.id/oagent/internal/kernel/session"
	"altalune.id/oagent/internal/kernel/tenant"
	"altalune.id/oagent/internal/org/member"
	"altalune.id/oagent/internal/project"
	"altalune.id/oagent/internal/testutil/fakes"
)

type fakeDirectory struct {
	orgs  []admin.OrgRow
	users []admin.UserRow
	err   error
}

func (f fakeDirectory) ListOrgs(context.Context) ([]admin.OrgRow, error)   { return f.orgs, f.err }
func (f fakeDirectory) ListUsers(context.Context) ([]admin.UserRow, error) { return f.users, f.err }

type fakeProjects struct {
	byOrg  map[uuid.UUID][]*project.Project
	scopes []uuid.UUID
}

func (f *fakeProjects) List(ctx context.Context, orgID uuid.UUID) ([]*project.Project, error) {
	f.scopes = append(f.scopes, tenant.Peek(ctx).OrgID)
	return f.byOrg[orgID], nil
}

type fakeUsers struct {
	suspended map[uuid.UUID]bool
	err       error
}

func (f *fakeUsers) Suspend(_ context.Context, id uuid.UUID, _ time.Time) error {
	if f.err != nil {
		return f.err
	}
	f.suspended[id] = true
	return nil
}

func (f *fakeUsers) Unsuspend(_ context.Context, id uuid.UUID) error {
	delete(f.suspended, id)
	return nil
}

type fakeMembers struct {
	byOrg  map[uuid.UUID][]member.Member
	scopes []uuid.UUID
}

func (f *fakeMembers) List(ctx context.Context, orgID uuid.UUID) ([]member.Member, error) {
	f.scopes = append(f.scopes, tenant.Peek(ctx).OrgID)
	return f.byOrg[orgID], nil
}

type fakeStaff map[uuid.UUID]bool

func (f fakeStaff) IsStaff(_ context.Context, id uuid.UUID) (bool, error) { return f[id], nil }

type platformFixture struct {
	svc      *admin.Service
	audit    *fakes.Auditor
	sessions *session.MemoryStore
	users    *fakeUsers
	projects *fakeProjects
	members  *fakeMembers
	sys      uuid.UUID
	orgID    uuid.UUID
	userID   uuid.UUID
	staffID  uuid.UUID
}

const staffPublic = "S1StGXR8Z5jdHi6BmyT2a"

func newPlatformFixture(t *testing.T) *platformFixture {
	t.Helper()
	f := &platformFixture{audit: &fakes.Auditor{}, sessions: session.NewMemoryStore(), users: &fakeUsers{suspended: map[uuid.UUID]bool{}},
		sys: uuid.New(), orgID: uuid.New(), userID: uuid.New(), staffID: uuid.New()}
	f.projects = &fakeProjects{byOrg: map[uuid.UUID][]*project.Project{f.orgID: {{ID: uuid.New(), PublicID: "p1", Slug: "web", Name: "Web"}}}}
	f.members = &fakeMembers{byOrg: map[uuid.UUID][]member.Member{f.orgID: {
		{Membership: member.Membership{Role: member.RoleOwner}, Email: "olga@example.com"},
		{Membership: member.Membership{Role: member.RoleMember}, Email: "mia@example.com"},
		{Membership: member.Membership{Role: member.RoleOwner}, Email: "otto@example.com"},
	}}}
	r := refs{
		orgs: map[string]uuid.UUID{orgPublic: f.orgID}, users: map[string]uuid.UUID{userPublic: f.userID, staffPublic: f.staffID},
		projects: map[string]uuid.UUID{},
	}
	dir := fakeDirectory{
		orgs:  []admin.OrgRow{{PublicID: orgPublic, Slug: "acme", Name: "Acme", Plan: "first", Members: 2, Projects: 1}, {PublicID: "other", Slug: "globex"}},
		users: []admin.UserRow{{PublicID: userPublic, Email: "ada@example.com"}, {PublicID: staffPublic, Email: "staff@example.com", Staff: true}},
	}
	f.svc = admin.NewService(limits.NewService(newMemStore(), limits.Config{Cloud: true}), r).
		WithAuditor(f.audit, fakes.Transactor{}, systemOrg(f.sys)).
		WithPlatform(admin.PlatformDeps{Directory: dir, Projects: f.projects, Users: f.users, Staff: fakeStaff{f.staffID: true}, Sessions: f.sessions, Activity: f.audit, Members: f.members})
	ctx := context.Background()
	require.NoError(t, f.sessions.Save(ctx, "s1", session.Principal{UserID: f.userID, Source: session.SourceLocal}, time.Now().Add(time.Hour)))
	require.NoError(t, f.sessions.Save(ctx, "s2", session.Principal{UserID: f.userID, Source: session.SourceOIDC}, time.Now().Add(time.Hour)))
	return f
}

func (f *platformFixture) live(t *testing.T, sid string) bool {
	t.Helper()
	_, ok, err := f.sessions.Load(context.Background(), sid)
	require.NoError(t, err)
	return ok
}

func TestSuspendUser_DeletesSessionsAndAudits(t *testing.T) {
	f := newPlatformFixture(t)
	row, err := f.svc.SuspendUser(context.Background(), userPublic, "  spam reports ")
	require.NoError(t, err)
	assert.Equal(t, userPublic, row.PublicID)
	assert.True(t, f.users.suspended[f.userID])
	assert.False(t, f.live(t, "s1"))
	assert.False(t, f.live(t, "s2"))
	assert.Equal(t, audit.Event{OrgID: f.sys, Action: "user.suspended", TargetKind: "user", TargetID: userPublic, Reason: "spam reports",
		Detail: map[string]string{"email": "ada@example.com"}}, f.audit.Last())
	assert.Equal(t, f.sys, f.audit.Orgs[0].OrgID)

	_, err = f.svc.UnsuspendUser(context.Background(), userPublic)
	require.NoError(t, err)
	assert.False(t, f.users.suspended[f.userID])
	assert.Equal(t, "user.unsuspended", f.audit.Last().Action)
	assert.Equal(t, map[string]string{"email": "ada@example.com"}, f.audit.Last().Detail)
	assert.Empty(t, f.audit.Last().Reason)
}

func TestSuspendUser_RefusesStaff(t *testing.T) {
	f := newPlatformFixture(t)
	_, err := f.svc.SuspendUser(context.Background(), staffPublic, "")
	c, _ := code(t, err)
	assert.Equal(t, apperror.CodeUserCannotSuspendStaff, c)
	assert.False(t, f.users.suspended[f.staffID])
	assert.Empty(t, f.audit.Events)
}

func TestSuspendUser_UnknownAndFailures(t *testing.T) {
	f := newPlatformFixture(t)
	_, err := f.svc.SuspendUser(context.Background(), "nope", "")
	assert.True(t, admin.IsTargetNotFoundError(err))
	_, err = f.svc.UnsuspendUser(context.Background(), "nope")
	assert.True(t, admin.IsTargetNotFoundError(err))

	f.users.err = errors.New("db down")
	_, err = f.svc.SuspendUser(context.Background(), userPublic, "")
	require.ErrorIs(t, err, f.users.err)
	assert.True(t, f.live(t, "s1"), "a failed suspend keeps the sessions")
	assert.Empty(t, f.audit.Events)
}

func TestListOrgsAndUsers(t *testing.T) {
	f := newPlatformFixture(t)
	orgs, err := f.svc.ListOrgs(context.Background())
	require.NoError(t, err)
	assert.Len(t, orgs, 2)
	users, err := f.svc.ListUsers(context.Background())
	require.NoError(t, err)
	assert.Len(t, users, 2)
}

func TestGetOrg_ProjectsUnderTargetScope(t *testing.T) {
	f := newPlatformFixture(t)
	row, projects, err := f.svc.GetOrg(context.Background(), orgPublic)
	require.NoError(t, err)
	assert.Equal(t, "acme", row.Slug)
	require.Len(t, projects, 1)
	assert.Equal(t, "p1", projects[0].PublicID)
	assert.Equal(t, []uuid.UUID{f.orgID}, f.projects.scopes, "projects are read under the target org's scope")
	assert.Equal(t, []string{"olga@example.com", "otto@example.com"}, row.Owners)
	assert.Equal(t, []uuid.UUID{f.orgID}, f.members.scopes, "owners are read under the target org's scope")

	_, _, err = f.svc.GetOrg(context.Background(), "nope")
	assert.True(t, admin.IsTargetNotFoundError(err))
}
