package controlplane

import (
	"context"
	"slices"

	"connectrpc.com/connect"

	authv1connect "altalune.id/oagent/gen/go/auth/v1/authv1connect"
	"altalune.id/oagent/gen/go/knowledge/v1/knowledgev1connect"
	mcpserverv1connect "altalune.id/oagent/gen/go/mcpserver/v1/mcpserverv1connect"
	"altalune.id/oagent/internal/kernel/authn"
	"altalune.id/oagent/internal/kernel/authz"
	"altalune.id/oagent/internal/kernel/db"
	"altalune.id/oagent/internal/kernel/session"
)

// SECURITY: supportCallsOut lists reads that spend the org's credentials or call its external services, refused in support.
var supportCallsOut = map[string]string{ //nolint:gochecknoglobals // a fixed list.
	mcpserverv1connect.McpServerServiceListMcpServerToolsProcedure: "opens the server's stored credential and calls the customer's MCP server",
	knowledgev1connect.KnowledgeServiceTestSearchProcedure:         "calls the customer's embedding provider on their key",
}

// SECURITY: in support, staff calls run unmarked, the person's own calls but Whoami are refused, and the rest only read.
func tenantFromPrincipal(table authn.PermissionTable) connect.UnaryInterceptorFunc {
	return func(next connect.UnaryFunc) connect.UnaryFunc {
		return func(ctx context.Context, req connect.AnyRequest) (connect.AnyResponse, error) {
			p := session.PrincipalFrom(ctx)
			ctx = session.WithTenant(ctx, p)
			if p.Support == nil {
				return next(ctx, req)
			}
			proc := req.Spec().Procedure
			perms := table[proc]
			if slices.Contains(perms, authz.StaffOnly) {
				return next(ctx, req)
			}
			marker := slices.Contains(perms, authz.AnyAuthenticated) || slices.Contains(perms, authz.PersonOnly)
			if marker && proc != authv1connect.AuthServiceWhoamiProcedure {
				return nil, &authz.SupportReadOnlyError{}
			}
			if _, out := supportCallsOut[proc]; out {
				return nil, &authz.SupportReadOnlyError{}
			}
			if p.ReadOnly() {
				ctx = db.WithReadOnly(ctx)
			}
			return next(ctx, req)
		}
	}
}
