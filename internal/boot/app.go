package boot

import (
	"context"

	"altalune.id/oagent/config"
	"altalune.id/oagent/internal/admin"
	"altalune.id/oagent/internal/kernel"
	"altalune.id/oagent/internal/kernel/limits"
	"altalune.id/oagent/internal/org/member"
	rootmcp "altalune.id/oagent/mcp"
	"altalune.id/oagent/worker"
)

// App is the wired runtime graph.
type App struct {
	Kernel     kernel.Kernel
	Services   *Services
	Supervisor *worker.Supervisor
	MCP        *rootmcp.Server

	mcpConfig         config.MCPConfig
	shutdownTelemetry func(context.Context) error
}

// Run starts every supervised worker until ctx is cancelled or one fails.
func (a *App) Run(ctx context.Context) error { return a.Supervisor.Run(ctx) }

// SetPassword replaces the password of the user with email and signs out every session of theirs.
func (a *App) SetPassword(ctx context.Context, email, password string) error {
	return a.Services.Auth.SetPassword(ctx, email, password)
}

// AddMember makes the existing user with email a member of the org orgPublicID, acting as the operator.
func (a *App) AddMember(ctx context.Context, email, orgPublicID string, role member.Role) (*member.Member, error) {
	return a.Services.Members.AddByEmail(ctx, member.Requester{Operator: true}, email, orgPublicID, role)
}

// ListLimits lists a plan's limits and every override, as the system actor.
func (a *App) ListLimits(ctx context.Context, plan string) (admin.LimitList, error) {
	return a.Services.Admin.ListLimits(ctx, plan)
}

// SetLimit sets a limit for a plan or one subject, as the system actor.
func (a *App) SetLimit(ctx context.Context, t admin.Target, key string, value int64) (limits.Def, int64, error) {
	return a.Services.Admin.SetLimit(ctx, t, key, value)
}

// UnsetLimit removes a plan's or one subject's limit, as the system actor.
func (a *App) UnsetLimit(ctx context.Context, t admin.Target, key string) (limits.Def, int64, error) {
	return a.Services.Admin.UnsetLimit(ctx, t, key)
}

// Close drains telemetry then closes the kernel's resources.
func (a *App) Close(ctx context.Context) error {
	err := a.shutdownTelemetry(ctx)
	if cerr := a.Kernel.Close(); cerr != nil && err == nil {
		err = cerr
	}
	return err
}
