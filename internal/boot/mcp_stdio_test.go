package boot

import (
	"bytes"
	"context"
	"encoding/json"
	"log/slog"
	"testing"

	"github.com/google/uuid"
	sdkmcp "github.com/modelcontextprotocol/go-sdk/mcp"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"altalune.id/oagent/apperror"
	"altalune.id/oagent/config"
	"altalune.id/oagent/internal/kernel"
	"altalune.id/oagent/internal/kernel/session"
	"altalune.id/oagent/internal/kernel/tenant"
	mcpinternal "altalune.id/oagent/internal/mcp"
	"altalune.id/oagent/internal/org"
	"altalune.id/oagent/internal/testutil/fakes"
	"altalune.id/oagent/mailer"
	rootmcp "altalune.id/oagent/mcp"
	"altalune.id/oagent/scope"
)

func stdioOrgs(store *fakes.OrgStore) *org.Service {
	return org.NewService(store, fakes.Transactor{}, nil)
}

func TestStdioOrg(t *testing.T) {
	a := &org.Org{ID: uuid.New(), PublicID: "org_aaa"}
	b := &org.Org{ID: uuid.New(), PublicID: "org_bbb"}

	t.Run("none", func(t *testing.T) {
		_, err := stdioOrg(t.Context(), stdioOrgs(&fakes.OrgStore{}), "")
		require.True(t, IsStdioNoOrgError(err), "got %v", err)
		ae, ok := apperror.AsAppError(err)
		require.True(t, ok)
		assert.Equal(t, apperror.CodeInstallRequired, ae.Code())
	})
	t.Run("the only org is picked", func(t *testing.T) {
		o, err := stdioOrg(t.Context(), stdioOrgs(&fakes.OrgStore{Orgs: []*org.Org{a}}), "")
		require.NoError(t, err)
		assert.Equal(t, a.ID, o.ID)
	})
	t.Run("several orgs need a choice", func(t *testing.T) {
		_, err := stdioOrg(t.Context(), stdioOrgs(&fakes.OrgStore{Orgs: []*org.Org{b, a}}), " ")
		choice, ok := err.(*StdioOrgChoiceError) //nolint:errorlint // the concrete type is the contract here.
		require.True(t, ok, "got %v", err)
		assert.Equal(t, []string{"org_aaa", "org_bbb"}, choice.IDs)
		assert.Contains(t, err.Error(), "--org-id")
		ae, ok := apperror.AsAppError(err)
		require.True(t, ok)
		assert.Equal(t, apperror.CodeValidation, ae.Code())
	})
	t.Run("the chosen org", func(t *testing.T) {
		o, err := stdioOrg(t.Context(), stdioOrgs(&fakes.OrgStore{Orgs: []*org.Org{a, b}, Org: b}), " org_bbb ")
		require.NoError(t, err)
		assert.Equal(t, b.ID, o.ID)
	})
	t.Run("an unknown org", func(t *testing.T) {
		_, err := stdioOrg(t.Context(), stdioOrgs(&fakes.OrgStore{Orgs: []*org.Org{a}, Org: a}), "org_nope")
		assert.True(t, org.IsNotFoundError(err), "got %v", err)
	})
}

// SECURITY: stdio serves exactly the allowlist: setup and read tools, nothing that sends, publishes, spends model budget or returns a secret.
func TestStdioRegistry_ServesOnlyTheAllowlist(t *testing.T) {
	full := mcpRegistry(&Services{Orgs: stdioOrgs(&fakes.OrgStore{})})
	for _, name := range stdioTools() {
		spec, ok := full.Spec(name)
		require.True(t, ok, "%s is on the allowlist but not registered", name)
		assert.False(t, spec.Destructive, name)
		assert.False(t, spec.AppOnly, name)
	}

	got := stdioRegistry(full).Names()
	assert.Equal(t, []string{
		"agent_create", "agent_get", "agent_list", "agent_update", "agent_update_draft", "agent_version_list",
		"approval_get", "approval_list", "auth_whoami",
		"channel_connection_get", "channel_connection_list",
		"end_user_get", "end_user_list",
		"knowledge_source_get", "knowledge_source_list",
		"mcp_server_get", "mcp_server_list",
		"member_list",
		"memory_list", "memory_store_create", "memory_store_get", "memory_store_list",
		"model_provider_get", "model_provider_list",
		"org_get", "org_list",
		"project_create", "project_get", "project_list",
		"run_get", "run_list",
		"thread_get", "thread_list", "thread_messages",
		"webhook_deliveries", "webhook_list",
		"widget_get", "widget_usage",
	}, got)
	for _, never := range []string{
		"agent_publish", "approval_decide", "member_invite", "webhook_create", "webhook_retry_failed",
		"knowledge_source_create_url", "knowledge_source_refresh", "knowledge_test_search", "mcp_server_tools",
		"org_create", "run_cancel", "memory_clear", "agent_delete",
		"widget_create", "widget_update", "widget_delete", "widget_end_sessions",
	} {
		assert.NotContains(t, got, never)
	}
}

func TestRunMCP_ActsAsTheSystemOfOneOrg(t *testing.T) {
	type seen struct {
		p   session.Principal
		org uuid.UUID
	}
	got := make(chan seen, 1)
	reg := rootmcp.NewRegistry()
	reg.Register(rootmcp.ToolSpec{Name: "probe", Scopes: []string{scope.AgentRead}, Handler: func(ctx context.Context, _ json.RawMessage) (json.RawMessage, error) {
		tc := tenant.Peek(ctx)
		got <- seen{p: session.PrincipalFrom(ctx), org: tc.OrgID}
		return json.RawMessage(`{}`), nil
	}}, nil)
	srv := rootmcp.NewServer(rootmcp.WithRegistry(reg), rootmcp.WithScopes(mcpinternal.ScopesFromContext))
	orgID := uuid.New()

	ctx, cancel := context.WithCancel(t.Context())
	defer cancel()
	clientT, serverT := sdkmcp.NewInMemoryTransports()
	go func() { _ = runMCP(ctx, srv, serverT, session.System(orgID)) }()
	cs, err := sdkmcp.NewClient(&sdkmcp.Implementation{Name: "t", Version: "v0"}, nil).Connect(ctx, clientT, nil)
	require.NoError(t, err)
	defer func() { _ = cs.Close() }()

	res, err := cs.CallTool(ctx, &sdkmcp.CallToolParams{Name: "probe"})
	require.NoError(t, err)
	require.False(t, res.IsError, "%+v", res.Content)
	s := <-got
	assert.Equal(t, session.System(orgID), s.p)
	assert.Equal(t, orgID, s.org)
}

func TestApp_RunMCPRefusesWithoutAnOrg(t *testing.T) {
	var logs bytes.Buffer
	app := &App{
		Kernel:   kernel.Kernel{Log: slog.New(slog.NewTextHandler(&logs, nil))},
		Services: &Services{Orgs: stdioOrgs(&fakes.OrgStore{})},
	}
	err := app.RunMCP(t.Context(), "")
	assert.True(t, IsStdioNoOrgError(err), "got %v", err)
	assert.NotContains(t, logs.String(), "serving")
}

func TestWithMailOutput(t *testing.T) {
	var buf bytes.Buffer
	o := newOptions()
	WithMailOutput(&buf)(o)
	assert.Same(t, &buf, o.mailOutput)
}

// SECURITY: with mail.driver console, the stdio process prints mail to the writer it was given, never to stdout.
func TestBuildMailer_ConsoleWritesToTheMailOutput(t *testing.T) {
	var buf bytes.Buffer
	m, err := buildMailer(config.Config{Mail: config.MailConfig{Driver: config.MailDriverConsole, From: "noreply@example.com"}}, &buf)
	require.NoError(t, err)
	require.NoError(t, m.Send(t.Context(), mailMessage()))
	assert.Contains(t, buf.String(), "Subject: hello")
}

func mailMessage() mailer.Message {
	return mailer.Message{To: "a@example.com", Subject: "hello", TextBody: "hi"}
}
