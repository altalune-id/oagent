package boot

import (
	"context"
	"errors"
	"slices"
	"strings"

	sdkmcp "github.com/modelcontextprotocol/go-sdk/mcp"

	"altalune.id/oagent/apperror"
	"altalune.id/oagent/internal/kernel/session"
	"altalune.id/oagent/internal/org"
	rootmcp "altalune.id/oagent/mcp"
)

// StdioNoOrgError reports `oagent mcp` on a deployment with no org yet.
type StdioNoOrgError struct{}

func (*StdioNoOrgError) Error() string { return "mcp: no org yet: finish the install first" }

// ToAppError maps the missing org to INS002.
func (e *StdioNoOrgError) ToAppError() *apperror.AppError {
	return apperror.New(apperror.CodeInstallRequired, e.Error())
}

// IsStdioNoOrgError reports whether err's tree contains a *StdioNoOrgError.
func IsStdioNoOrgError(err error) bool {
	_, ok := errors.AsType[*StdioNoOrgError](err)
	return ok
}

// StdioOrgChoiceError reports `oagent mcp` with no --org-id while several orgs exist.
type StdioOrgChoiceError struct {
	IDs []string
}

func (e *StdioOrgChoiceError) Error() string {
	return "mcp: several orgs exist; pass --org-id with one of: " + strings.Join(e.IDs, ", ")
}

// ToAppError maps the missing choice to GEN004.
func (e *StdioOrgChoiceError) ToAppError() *apperror.AppError {
	return apperror.New(apperror.CodeValidation, e.Error())
}

// RunMCP serves the stdio MCP tools as the system principal of one org until ctx ends or the client disconnects.
func (a *App) RunMCP(ctx context.Context, orgPublicID string) error {
	o, err := stdioOrg(ctx, a.Services.Orgs, orgPublicID)
	if err != nil {
		return err
	}
	log := orDiscard(a.Kernel.Log)
	srv := newMCPServer(a.mcpConfig, stdioRegistry(mcpRegistry(a.Services)), log)
	log.InfoContext(ctx, "mcp: stdio serving as system", "org", o.PublicID, "tools", len(srv.Registry().Names()))
	return runMCP(ctx, srv, &sdkmcp.StdioTransport{}, session.System(o.ID))
}

// SECURITY: stdio is trusted as far as holding the DB DSN, so it acts as the system principal pinned to one org, never "no Principal".
func runMCP(ctx context.Context, srv *rootmcp.Server, t sdkmcp.Transport, p session.Principal) error {
	return srv.SDK().Run(session.WithTenant(session.PrincipalInto(ctx, p), p), t)
}

func stdioOrg(ctx context.Context, orgs *org.Service, publicID string) (*org.Org, error) {
	if publicID = strings.TrimSpace(publicID); publicID != "" {
		return orgs.ByPublicID(ctx, publicID)
	}
	all, err := orgs.ListAll(ctx)
	if err != nil {
		return nil, err
	}
	switch len(all) {
	case 0:
		return nil, &StdioNoOrgError{}
	case 1:
		return all[0], nil
	}
	ids := make([]string, 0, len(all))
	for _, o := range all {
		ids = append(ids, o.PublicID)
	}
	slices.Sort(ids)
	return nil, &StdioOrgChoiceError{IDs: ids}
}

// SECURITY: an allowlist: a new tool stays off until named here; nothing that sends, publishes, spends model budget or returns a secret.
func stdioTools() []string {
	return []string{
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
	}
}

func stdioRegistry(full *rootmcp.Registry) *rootmcp.Registry {
	out := rootmcp.NewRegistry()
	for _, name := range stdioTools() {
		if spec, ok := full.Spec(name); ok {
			out.Register(spec, full.HandlerFor(name))
		}
	}
	return out
}
