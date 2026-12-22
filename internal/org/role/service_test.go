package role_test

import (
	"context"
	"errors"
	"testing"

	"github.com/google/uuid"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"altalune.id/oagent/apperror"
	"altalune.id/oagent/internal/kernel/audit"
	"altalune.id/oagent/internal/kernel/authz"
	"altalune.id/oagent/internal/kernel/limits"
	"altalune.id/oagent/internal/org/member"
	"altalune.id/oagent/internal/org/role"
	"altalune.id/oagent/internal/testutil/fakes"
	"altalune.id/oagent/scope"
)

type actors map[uuid.UUID][]string

func (a actors) PermissionsIn(_ context.Context, _, userID uuid.UUID) ([]string, error) {
	return a[userID], nil
}

type systemOrg uuid.UUID

func (s systemOrg) SystemOrgID(context.Context) (uuid.UUID, error) { return uuid.UUID(s), nil }

type fixture struct {
	store  *fakes.RoleStore
	lim    *fakes.Limits
	aud    *fakes.Auditor
	svc    *role.Service
	org    uuid.UUID
	sys    uuid.UUID
	owner  member.Requester
	people actors
}

func newFixture(t *testing.T, cloud bool) *fixture {
	t.Helper()
	f := &fixture{
		store: &fakes.RoleStore{Holders: map[uuid.UUID]int64{}}, lim: &fakes.Limits{Max: map[limits.Key]int64{}}, aud: &fakes.Auditor{},
		org: uuid.New(), sys: uuid.New(), owner: member.Requester{UserID: uuid.New()}, people: actors{},
	}
	f.people[f.owner.UserID] = member.BuiltinPermissions(member.RoleOwner)
	f.svc = role.NewService(f.store, fakes.Transactor{}, apperror.NewReporter(nil, false).Unexpected).
		WithActors(f.people).WithLimits(f.lim).WithAuditor(f.aud).WithSystemOrg(systemOrg(f.sys), cloud)
	return f
}

func viewer() role.Input {
	return role.Input{Name: "Viewer", Description: "Reads agents", Permissions: []string{scope.AgentRead, scope.ProjectRead}}
}

func TestCreate_StoresTheRoleAndAudits(t *testing.T) {
	f := newFixture(t, true)
	r, err := f.svc.Create(t.Context(), f.owner, f.org, viewer())
	require.NoError(t, err)
	got, err := f.svc.Get(t.Context(), f.org, r.ID)
	require.NoError(t, err)
	assert.Equal(t, "Viewer", got.Name)
	assert.Equal(t, []string{scope.AgentRead, scope.ProjectRead}, got.Permissions)
	assert.Equal(t, audit.Event{OrgID: f.org, Action: "role.created", TargetKind: "role", TargetID: r.PublicID,
		Detail: map[string]string{"name": "Viewer", "permissions": "agent:read,project:read"}}, f.aud.Last())
	assert.Equal(t, []limits.Subject{{Kind: limits.SubjectOrg, ID: f.org}}, f.lim.Locked)
}

func TestCreate_RefusedInCloudSystemOrg(t *testing.T) {
	f := newFixture(t, true)
	_, err := f.svc.Create(t.Context(), f.owner, f.sys, viewer())
	require.True(t, role.IsSystemOrgError(err), "got %v", err)
	assert.Equal(t, apperror.CodeRoleSystemOrg, codeOf(t, err))
	assert.Empty(t, f.aud.Events)
}

func TestCreate_AllowedInSelfhostedSystemOrg(t *testing.T) {
	f := newFixture(t, false)
	_, err := f.svc.Create(t.Context(), f.owner, f.sys, viewer())
	require.NoError(t, err)
}

func TestCreate_RefusesAtCustomRoles(t *testing.T) {
	f := newFixture(t, true)
	f.lim.Max[limits.OrgCustomRoles] = 2
	for _, name := range []string{"A", "B"} {
		in := viewer()
		in.Name = name
		_, err := f.svc.Create(t.Context(), f.owner, f.org, in)
		require.NoError(t, err)
	}
	_, err := f.svc.Create(t.Context(), f.owner, f.org, viewer())
	re, ok := errors.AsType[*limits.ReachedError](err)
	require.True(t, ok, "got %v", err)
	assert.Equal(t, limits.OrgCustomRoles, re.Key)
	list, err := f.svc.List(t.Context(), f.org)
	require.NoError(t, err)
	assert.Len(t, list, 2)
}

func TestCreate_EscalationRefused(t *testing.T) {
	f := newFixture(t, true)
	admin := member.Requester{UserID: uuid.New()}
	f.people[admin.UserID] = append(member.BuiltinPermissions(member.RoleAdmin), scope.RoleWrite)
	in := viewer()
	in.Permissions = []string{scope.AgentRead, scope.OrgWrite}
	_, err := f.svc.Create(t.Context(), admin, f.org, in)
	require.True(t, member.IsRoleNotAllowedError(err), "a permission the actor lacks: got %v", err)
	assert.Equal(t, apperror.CodeMemberRoleNotAllowed, codeOf(t, err))

	_, err = f.svc.Create(t.Context(), admin, f.org, viewer())
	require.NoError(t, err, "within the actor's permissions")
}

func TestCreate_NeedsRoleWrite(t *testing.T) {
	f := newFixture(t, true)
	admin := member.Requester{UserID: uuid.New()}
	f.people[admin.UserID] = member.BuiltinPermissions(member.RoleAdmin)
	_, err := f.svc.Create(t.Context(), admin, f.org, viewer())
	fe, ok := errors.AsType[*authz.ForbiddenError](err)
	require.True(t, ok, "got %v", err)
	assert.Equal(t, scope.RoleWrite, fe.Permission)

	_, err = f.svc.Create(t.Context(), member.Requester{UserID: uuid.New()}, f.org, viewer())
	assert.True(t, authz.IsForbiddenError(err), "a non-member holds nothing")
	_, err = f.svc.Create(t.Context(), member.Requester{}, f.org, viewer())
	assert.True(t, authz.IsForbiddenError(err), "no person and no operator")
	_, err = f.svc.Create(t.Context(), member.Requester{Operator: true}, f.org, viewer())
	require.NoError(t, err, "the operator may")
}

func TestCreate_DuplicateName(t *testing.T) {
	f := newFixture(t, true)
	_, err := f.svc.Create(t.Context(), f.owner, f.org, viewer())
	require.NoError(t, err)
	in := viewer()
	in.Name = "VIEWER"
	_, err = f.svc.Create(t.Context(), f.owner, f.org, in)
	require.True(t, role.IsAlreadyExistsError(err), "got %v", err)
	ae, ok := apperror.AsAppError(err)
	require.True(t, ok)
	assert.Equal(t, apperror.CodeRoleAlreadyExists, ae.Code())
	assert.Equal(t, "VIEWER", ae.Meta()["name"])
	assert.Len(t, f.aud.Events, 1)
}

func TestUpdate_EditsAndAudits(t *testing.T) {
	f := newFixture(t, true)
	r, err := f.svc.Create(t.Context(), f.owner, f.org, viewer())
	require.NoError(t, err)
	in := role.Input{Name: "Reader", Permissions: []string{scope.AgentRead}}
	got, err := f.svc.Update(t.Context(), f.owner, f.org, r.ID, in)
	require.NoError(t, err)
	assert.Equal(t, "Reader", got.Name)
	assert.Equal(t, audit.Event{OrgID: f.org, Action: "role.updated", TargetKind: "role", TargetID: r.PublicID,
		Detail: map[string]string{"name": "Reader", "from_permissions": "agent:read,project:read", "permissions": "agent:read"}}, f.aud.Last())
}

func TestUpdate_EscalationRefusedOnOldAndNewPermissions(t *testing.T) {
	f := newFixture(t, true)
	in := viewer()
	in.Permissions = []string{scope.AgentRead, scope.OrgWrite}
	r, err := f.svc.Create(t.Context(), f.owner, f.org, in)
	require.NoError(t, err)
	editor := member.Requester{UserID: uuid.New()}
	f.people[editor.UserID] = []string{scope.RoleWrite, scope.AgentRead, scope.ProjectRead}

	_, err = f.svc.Update(t.Context(), editor, f.org, r.ID, viewer())
	assert.True(t, member.IsRoleNotAllowedError(err), "the role holds org:write, which the editor lacks: %v", err)

	r2, err := f.svc.Create(t.Context(), f.owner, f.org, role.Input{Name: "Mini", Permissions: []string{scope.AgentRead}})
	require.NoError(t, err)
	_, err = f.svc.Update(t.Context(), editor, f.org, r2.ID, role.Input{Name: "Mini", Permissions: []string{scope.AgentRead, scope.OrgWrite}})
	assert.True(t, member.IsRoleNotAllowedError(err), "granting org:write: %v", err)
	_, err = f.svc.Update(t.Context(), editor, f.org, r2.ID, role.Input{Name: "Mini", Permissions: []string{scope.AgentRead, scope.ProjectRead}})
	require.NoError(t, err)
}

func TestUpdate_UnknownRole(t *testing.T) {
	f := newFixture(t, true)
	_, err := f.svc.Update(t.Context(), f.owner, f.org, uuid.New(), viewer())
	require.True(t, role.IsNotFoundError(err))
	assert.Equal(t, apperror.CodeRoleNotFound, codeOf(t, err))
}

func TestDelete_RefusedWhileHeld(t *testing.T) {
	f := newFixture(t, true)
	r, err := f.svc.Create(t.Context(), f.owner, f.org, viewer())
	require.NoError(t, err)
	f.store.Holders[r.ID] = 1
	err = f.svc.Delete(t.Context(), f.owner, f.org, r.ID)
	require.True(t, role.IsInUseError(err), "got %v", err)
	assert.Equal(t, apperror.CodeRoleInUse, codeOf(t, err))
	assert.Empty(t, f.store.Deleted)

	f.store.Holders[r.ID] = 0
	require.NoError(t, f.svc.Delete(t.Context(), f.owner, f.org, r.ID))
	assert.Equal(t, []uuid.UUID{r.ID}, f.store.Deleted)
	assert.Equal(t, audit.Event{OrgID: f.org, Action: "role.deleted", TargetKind: "role", TargetID: r.PublicID,
		Detail: map[string]string{"name": "Viewer", "permissions": "agent:read,project:read"}}, f.aud.Last())
}

func TestDelete_EscalationRefused(t *testing.T) {
	f := newFixture(t, true)
	in := viewer()
	in.Permissions = []string{scope.OrgWrite}
	r, err := f.svc.Create(t.Context(), f.owner, f.org, in)
	require.NoError(t, err)
	editor := member.Requester{UserID: uuid.New()}
	f.people[editor.UserID] = []string{scope.RoleWrite, scope.AgentRead}
	err = f.svc.Delete(t.Context(), editor, f.org, r.ID)
	assert.True(t, member.IsRoleNotAllowedError(err), "got %v", err)
}

func TestPermissions_ReadsTheRow(t *testing.T) {
	f := newFixture(t, true)
	r, err := f.svc.Create(t.Context(), f.owner, f.org, viewer())
	require.NoError(t, err)
	perms, err := f.svc.Permissions(t.Context(), f.org, r.ID)
	require.NoError(t, err)
	assert.Equal(t, []string{scope.AgentRead, scope.ProjectRead}, perms)
	_, err = f.svc.Permissions(t.Context(), uuid.New(), r.ID)
	assert.True(t, role.IsNotFoundError(err), "another org's role is not found")
}

func TestService_UnexpectedStoreErrorIsReported(t *testing.T) {
	f := newFixture(t, true)
	f.store.Err = errors.New("boom")
	_, err := f.svc.List(t.Context(), f.org)
	ae, ok := errors.AsType[*apperror.AppError](err)
	require.True(t, ok)
	assert.Equal(t, apperror.CodeUnexpected, ae.Code())
}

func TestResolve_FindsTheRoleAndItsOrg(t *testing.T) {
	f := newFixture(t, true)
	r, err := f.svc.Create(t.Context(), f.owner, f.org, viewer())
	require.NoError(t, err)
	id, orgID, err := f.svc.Resolve(t.Context(), r.PublicID)
	require.NoError(t, err)
	assert.Equal(t, r.ID, id)
	assert.Equal(t, f.org, orgID)
	_, _, err = f.svc.Resolve(t.Context(), "nope")
	assert.True(t, role.IsNotFoundError(err))
}

func codeOf(t *testing.T, err error) apperror.Code {
	t.Helper()
	ae, ok := apperror.AsAppError(err)
	require.True(t, ok, "not typed: %v", err)
	return ae.Code()
}

type grantCalls struct{ calls [][2]uuid.UUID }

func (g *grantCalls) RevokeLostAccess(_ context.Context, orgID, userID uuid.UUID) error {
	g.calls = append(g.calls, [2]uuid.UUID{orgID, userID})
	return nil
}

func TestUpdate_DroppedPermissionRechecksGrants(t *testing.T) {
	f := newFixture(t, true)
	g := &grantCalls{}
	f.svc.WithGrants(g)
	in := viewer()
	in.Permissions = []string{scope.AgentRead, scope.McpserverWrite}
	r, err := f.svc.Create(t.Context(), f.owner, f.org, in)
	require.NoError(t, err)

	_, err = f.svc.Update(t.Context(), f.owner, f.org, r.ID, role.Input{Name: "Viewer", Permissions: []string{scope.AgentRead, scope.McpserverWrite, scope.ProjectRead}})
	require.NoError(t, err)
	assert.Empty(t, g.calls, "a permission only added")

	_, err = f.svc.Update(t.Context(), f.owner, f.org, r.ID, role.Input{Name: "Viewer", Permissions: []string{scope.AgentRead}})
	require.NoError(t, err)
	assert.Equal(t, [][2]uuid.UUID{{f.org, uuid.Nil}}, g.calls)
}
