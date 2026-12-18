package apikey

import (
	"context"

	"github.com/google/uuid"

	"altalune.id/oagent/internal/kernel/audit"
	"altalune.id/oagent/internal/org/member"
)

// Projects resolves an organization's project ids so a grant can only name its own projects.
type Projects interface {
	ProjectIDs(ctx context.Context, orgID uuid.UUID) ([]uuid.UUID, error)
}

// OwnerRoles finds a person's role in an org (ok is false when they are not a member) and whether they are suspended.
type OwnerRoles interface {
	Role(ctx context.Context, orgID, userID uuid.UUID) (role member.Role, ok bool, err error)
	Suspended(ctx context.Context, userID uuid.UUID) (bool, error)
}

// Refs turns org, project and resource public ids into ids and back; ok is false for an unknown public id.
type Refs interface {
	OrgID(ctx context.Context, publicID string) (id uuid.UUID, ok bool, err error)
	ProjectID(ctx context.Context, publicID string) (id, orgID uuid.UUID, ok bool, err error)
	ProjectPublicID(ctx context.Context, id uuid.UUID) (string, error)
	// ResourceID resolves an agent's or a webhook endpoint's public id within orgID.
	ResourceID(ctx context.Context, orgID uuid.UUID, publicID string) (id uuid.UUID, ok bool, err error)
	// ResourcePublicID reports ok false for a resource that no longer exists.
	ResourcePublicID(ctx context.Context, orgID, id uuid.UUID) (publicID string, ok bool, err error)
}

// Auditor records a key created or revoked; it joins the transaction on ctx.
type Auditor interface {
	Record(ctx context.Context, e audit.Event) error
}
