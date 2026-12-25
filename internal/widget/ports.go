package widget

import (
	"context"

	"github.com/google/uuid"

	"altalune.id/oagent/internal/kernel/audit"
)

// Agents tells the widget about the agent it shows.
type Agents interface {
	// Resolve names publicID's agent in any org; ok is false for an unknown id.
	Resolve(ctx context.Context, publicID string) (ref AgentRef, ok bool, err error)
	PublicID(ctx context.Context, id uuid.UUID) (string, error)
	// CostLimit reports whether the agent of the org on ctx is published, and its published cost limit per run in cents.
	CostLimit(ctx context.Context, id uuid.UUID) (published bool, cents int32, err error)
}

// Auditor records an event on the unit of work ctx carries; *audit.Writer is one.
type Auditor interface {
	Record(ctx context.Context, e audit.Event) error
}

// Refs names orgs and projects by public id for the handler.
type Refs interface {
	OrgPublicID(ctx context.Context, id uuid.UUID) (string, error)
	ProjectPublicID(ctx context.Context, id uuid.UUID) (string, error)
	UserPublicID(ctx context.Context, id uuid.UUID) (string, error)
}
