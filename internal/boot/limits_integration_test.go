//go:build integration

package boot

import (
	"bytes"
	"context"
	"net/http"
	"strings"
	"testing"
	"time"

	"connectrpc.com/connect"
	"github.com/google/uuid"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"golang.org/x/sync/errgroup"

	agentv1 "altalune.id/oagent/gen/go/agent/v1"
	"altalune.id/oagent/gen/go/agent/v1/agentv1connect"
	invitev1 "altalune.id/oagent/gen/go/invite/v1"
	"altalune.id/oagent/gen/go/invite/v1/invitev1connect"
	orgv1 "altalune.id/oagent/gen/go/org/v1"
	"altalune.id/oagent/gen/go/org/v1/orgv1connect"
	projectv1 "altalune.id/oagent/gen/go/project/v1"
	"altalune.id/oagent/gen/go/project/v1/projectv1connect"
	"altalune.id/oagent/internal/agent"
	"altalune.id/oagent/internal/apiclient"
	"altalune.id/oagent/internal/apikey"
	"altalune.id/oagent/internal/kernel/limits"
	"altalune.id/oagent/internal/kernel/session"
	"altalune.id/oagent/internal/kernel/tenant"
	"altalune.id/oagent/internal/org"
	"altalune.id/oagent/internal/org/member"
	"altalune.id/oagent/internal/project"
	"altalune.id/oagent/internal/user"
	"altalune.id/oagent/scope"
)

func (f *apiFixture) override(t *testing.T, kind limits.SubjectKind, id uuid.UUID, key limits.Key, v int64) {
	t.Helper()
	require.NoError(t, f.svcs.Limits.SetOverride(t.Context(), limits.Subject{Kind: kind, ID: id}, key, v, uuid.Nil))
}

func (f *apiFixture) person(t *testing.T, email string) uuid.UUID {
	t.Helper()
	u, err := f.svcs.Users.Create(t.Context(), user.CreateRequest{Email: email, Name: email, Password: "quiet-forest-lamp-9"})
	require.NoError(t, err)
	return u.ID
}

type slowLimits struct{ *limits.Service }

func (s slowLimits) Check(ctx context.Context, key limits.Key, sub limits.Subject, used int64) error {
	time.Sleep(200 * time.Millisecond)
	return s.Service.Check(ctx, key, sub, used)
}

func raceTwo(t *testing.T, a, b func(ctx context.Context) error) []error {
	t.Helper()
	errs := make([]error, 2)
	var g errgroup.Group
	g.Go(func() error { errs[0] = a(t.Context()); return nil })
	g.Go(func() error { errs[1] = b(t.Context()); return nil })
	done := make(chan struct{})
	go func() {
		_ = g.Wait()
		close(done)
	}()
	select {
	case <-done:
	case <-time.After(5 * time.Second):
		t.Fatal("the two creates did not both return within 5s")
	}
	return errs
}

func exactlyOneRefused(t *testing.T, errs []error) {
	t.Helper()
	refused := 0
	for _, err := range errs {
		if err == nil {
			continue
		}
		require.True(t, limits.IsReachedError(err), "only a limit refusal is expected: %v", err)
		refused++
	}
	assert.Equal(t, 1, refused, "exactly one of the two creates is refused")
}

func TestLimits_ConcurrentCreatesStopAtTheLimit(t *testing.T) {
	const n = 2
	f := newCloudAPIFixture(t)
	ctx := t.Context()
	slow := slowLimits{f.svcs.Limits}
	f.svcs.Orgs.WithLimits(slow)
	f.svcs.Members.WithLimits(slow)
	f.svcs.Projects.WithLimits(slow)
	f.svcs.Agents.WithLimits(slow)

	t.Run("user.orgs_created", func(t *testing.T) {
		creator := f.person(t, "creator@example.com")
		f.override(t, limits.SubjectUser, creator, limits.UserOrgsCreated, n)
		f.override(t, limits.SubjectUser, creator, limits.UserOrgsJoined, limits.Unlimited)
		_, err := f.svcs.Orgs.Create(ctx, org.CreateRequest{Name: "Seed", CreatedBy: creator})
		require.NoError(t, err)
		create := func(ctx context.Context) error {
			_, err := f.svcs.Orgs.Create(ctx, org.CreateRequest{Name: "Race", CreatedBy: creator})
			return err
		}
		exactlyOneRefused(t, raceTwo(t, create, create))
		count, err := f.svcs.OrgStore.CountCreatedBy(ctx, creator)
		require.NoError(t, err)
		assert.Equal(t, int64(n), count)
	})

	t.Run("user.orgs_joined", func(t *testing.T) {
		joiner := f.person(t, "joiner@example.com")
		f.override(t, limits.SubjectUser, joiner, limits.UserOrgsJoined, n)
		seed, x, y := f.newOrg(t, "joined-seed"), f.newOrg(t, "joined-x"), f.newOrg(t, "joined-y")
		_, err := f.svcs.Members.Add(ctx, seed.ID, joiner, member.RoleMember)
		require.NoError(t, err)
		exactlyOneRefused(t, raceTwo(t,
			func(ctx context.Context) error {
				_, err := f.svcs.Members.Add(ctx, x.ID, joiner, member.RoleMember)
				return err
			},
			func(ctx context.Context) error {
				_, err := f.svcs.Members.Add(ctx, y.ID, joiner, member.RoleMember)
				return err
			},
		))
		ms, err := f.svcs.Members.ListByUser(ctx, joiner)
		require.NoError(t, err)
		assert.Len(t, ms, n)
	})

	t.Run("org.members", func(t *testing.T) {
		o := f.newOrg(t, "members-org")
		f.override(t, limits.SubjectOrg, o.ID, limits.OrgMembers, n)
		_, err := f.svcs.Members.Add(ctx, o.ID, f.person(t, "m0@example.com"), member.RoleOwner)
		require.NoError(t, err)
		a, b := f.person(t, "m1@example.com"), f.person(t, "m2@example.com")
		exactlyOneRefused(t, raceTwo(t,
			func(ctx context.Context) error {
				_, err := f.svcs.Members.Add(ctx, o.ID, a, member.RoleMember)
				return err
			},
			func(ctx context.Context) error {
				_, err := f.svcs.Members.Add(ctx, o.ID, b, member.RoleMember)
				return err
			},
		))
		count, err := f.svcs.Members.CountMembers(ctx, o.ID)
		require.NoError(t, err)
		assert.Equal(t, int64(n), count)
	})

	t.Run("org.projects", func(t *testing.T) {
		o := f.newOrg(t, "projects-org")
		f.override(t, limits.SubjectOrg, o.ID, limits.OrgProjects, n)
		create := func(ctx context.Context) error {
			_, err := f.svcs.Projects.Create(ctx, project.CreateRequest{OrgID: o.ID, Name: "Race"})
			return err
		}
		exactlyOneRefused(t, raceTwo(t, create, create))
		ps, err := f.svcs.Projects.List(tenant.WithOrg(ctx, o.ID), o.ID)
		require.NoError(t, err)
		assert.Len(t, ps, n)
	})

	t.Run("project.agents", func(t *testing.T) {
		o := f.newOrg(t, "agents-org")
		p, err := f.svcs.Projects.BySlug(tenant.WithOrg(ctx, o.ID), o.ID, "main")
		require.NoError(t, err)
		f.override(t, limits.SubjectProject, p.ID, limits.ProjectAgents, n)
		_, err = f.svcs.Agents.Create(ctx, agent.CreateRequest{OrgID: o.ID, ProjectID: p.ID, Name: "Seed"})
		require.NoError(t, err)
		create := func(ctx context.Context) error {
			_, err := f.svcs.Agents.Create(ctx, agent.CreateRequest{OrgID: o.ID, ProjectID: p.ID, Name: "Race"})
			return err
		}
		exactlyOneRefused(t, raceTwo(t, create, create))
		as, err := f.svcs.Agents.List(tenant.WithOrg(ctx, o.ID), p.ID)
		require.NoError(t, err)
		assert.Len(t, as, n)
	})
}

func limitCode(t *testing.T, err error) {
	t.Helper()
	require.Error(t, err)
	assert.Equal(t, "LIM001", connectCode(t, err), "%v", err)
}

func mcpRefused(t *testing.T, f *apiFixture, key, call string) {
	t.Helper()
	status, _, body := f.mcpCall(t, key, `{"jsonrpc":"2.0","id":1,"method":"tools/call","params":`+call+`}`)
	require.Equal(t, http.StatusOK, status, string(body))
	assert.Contains(t, string(body), `"isError":true`, "%s: %s", call, body)
	assert.Contains(t, string(body), "LIM001", "%s: %s", call, body)
}

func cliRefused(t *testing.T, c *apiclient.Client, args ...string) {
	t.Helper()
	buf := new(bytes.Buffer)
	root := cliRoot(c)
	root.SetOut(buf)
	root.SetErr(buf)
	root.SetArgs(append(args, "--output", "json"))
	err := root.ExecuteContext(t.Context())
	require.Error(t, err, "%v: %s", args, buf.String())
	assert.Equal(t, "LIM001", connectCode(t, err), "%v", args)
}

// SECURITY: every counted create answers LIM001 at its limit on every surface that exposes it, so no path skips the check.
func TestLimits_EveryCountedSaveChecks(t *testing.T) {
	f := newCloudAPIFixture(t)
	ctx := t.Context()
	o := f.newOrg(t, "limited-org")
	main, err := f.svcs.Projects.BySlug(tenant.WithOrg(ctx, o.ID), o.ID, "main")
	require.NoError(t, err)
	cookie, p, ownerID := f.personCookieIn(t, o.ID, "limited-owner@example.com", member.RoleOwner)
	require.Equal(t, ownerID, p.UserID)
	c := apiclient.New(strings.TrimSuffix(f.url, "/api"), apiclient.Credential{Session: strings.TrimPrefix(cookie, session.CookieName+"=")})

	f.override(t, limits.SubjectUser, ownerID, limits.UserOrgsCreated, 0)
	f.override(t, limits.SubjectOrg, o.ID, limits.OrgProjects, 1)
	f.override(t, limits.SubjectProject, main.ID, limits.ProjectAgents, 0)
	f.override(t, limits.SubjectOrg, o.ID, limits.OrgMembers, 1)

	_, err = orgv1connect.NewOrgServiceClient(http.DefaultClient, f.url).CreateOrg(ctx,
		withCookie(connect.NewRequest(&orgv1.CreateOrgRequest{Name: "Second"}), cookie))
	limitCode(t, err)
	_, err = projectv1connect.NewProjectServiceClient(http.DefaultClient, f.url).CreateProject(ctx,
		withCookie(connect.NewRequest(&projectv1.CreateProjectRequest{OrgId: o.PublicID, Name: "Second"}), cookie))
	limitCode(t, err)
	_, err = agentv1connect.NewAgentServiceClient(http.DefaultClient, f.url).CreateAgent(ctx,
		withCookie(connect.NewRequest(&agentv1.CreateAgentRequest{OrgId: o.PublicID, ProjectId: main.PublicID, Name: "Bot"}), cookie))
	limitCode(t, err)
	_, err = invitev1connect.NewInviteServiceClient(http.DefaultClient, f.url).CreateInvite(ctx,
		withCookie(connect.NewRequest(&invitev1.CreateInviteRequest{OrgId: o.PublicID, Email: "new@example.com", Role: "member"}), cookie))
	limitCode(t, err)

	cliRefused(t, c, "org", "create", "--name", "Second")
	cliRefused(t, c, "project", "create", "--org-id", o.PublicID, "--name", "Second")
	cliRefused(t, c, "agent", "create", "--org-id", o.PublicID, "--project-id", main.PublicID, "--name", "Bot")
	cliRefused(t, c, "invite", "create", "--org-id", o.PublicID, "--email", "new@example.com")

	key := f.mintKey(t, apikey.CreateRequest{OrgID: o.ID, Kind: apikey.KindOrg, Scopes: []string{scope.ProjectWrite, scope.AgentWrite}, AllProjects: true})
	mcpRefused(t, f, key, `{"name":"project_create","arguments":{"orgId":"`+o.PublicID+`","name":"Second"}}`)
	mcpRefused(t, f, key, `{"name":"agent_create","arguments":{"orgId":"`+o.PublicID+`","projectId":"`+main.PublicID+`","name":"Bot"}}`)

	newcomer := f.person(t, "newcomer@example.com")
	_, err = f.svcs.Members.AddByEmail(ctx, member.Requester{Operator: true}, "newcomer@example.com", o.PublicID, member.RoleMember)
	assert.True(t, limits.IsReachedError(err), "the operator's member add: %v", err)
	_, err = f.svcs.Members.Find(ctx, o.ID, newcomer)
	assert.True(t, member.IsNotFoundError(err), "no membership row")

	ps, err := f.svcs.Projects.List(tenant.WithOrg(ctx, o.ID), o.ID)
	require.NoError(t, err)
	assert.Len(t, ps, 1, "no project was saved")
	as, err := f.svcs.Agents.List(tenant.WithOrg(ctx, o.ID), main.ID)
	require.NoError(t, err)
	assert.Empty(t, as, "no agent was saved")
}
