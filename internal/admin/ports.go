package admin

import (
	"context"

	"github.com/google/uuid"

	"altalune.id/oagent/internal/kernel/audit"
	"altalune.id/oagent/internal/kernel/limits"
)

// Limits reads and edits plan values and overrides.
type Limits interface {
	Default(key limits.Key) (int64, error)
	Effective(ctx context.Context, key limits.Key, sub limits.Subject) (int64, error)
	SetPlan(ctx context.Context, plan string, key limits.Key, value int64, by uuid.UUID) error
	ClearPlan(ctx context.Context, plan string, key limits.Key) error
	SetOverride(ctx context.Context, sub limits.Subject, key limits.Key, value int64, by uuid.UUID) error
	ClearOverride(ctx context.Context, sub limits.Subject, key limits.Key) error
	ListPlan(ctx context.Context, plan string) ([]limits.PlanEntry, error)
	ListOverrides(ctx context.Context) ([]limits.Override, error)
}

// Refs turns org, user and project public ids into ids and back; ok is false for an unknown public id.
type Refs interface {
	OrgID(ctx context.Context, publicID string) (id uuid.UUID, ok bool, err error)
	UserID(ctx context.Context, publicID string) (id uuid.UUID, ok bool, err error)
	ProjectID(ctx context.Context, publicID string) (id, orgID uuid.UUID, ok bool, err error)
	OrgPublicID(ctx context.Context, id uuid.UUID) (string, error)
	UserPublicID(ctx context.Context, id uuid.UUID) (string, error)
	ProjectPublicID(ctx context.Context, id uuid.UUID) (string, error)
}

// Auditor records a platform change; it joins the transaction on ctx.
type Auditor interface {
	Record(ctx context.Context, e audit.Event) error
}

// SystemOrg names the deployment's system org, where platform changes are recorded.
type SystemOrg interface {
	SystemOrgID(ctx context.Context) (uuid.UUID, error)
}
