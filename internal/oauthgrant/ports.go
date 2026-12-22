package oauthgrant

import (
	"context"

	"github.com/google/uuid"

	"altalune.id/oagent/internal/kernel/outbox"
)

// Access reads a member's permissions in an org; boot adapts member.Service. A non-member holds nil.
type Access interface {
	// PermissionsIn locks the membership FOR SHARE until the transaction on ctx ends.
	PermissionsIn(ctx context.Context, orgID, userID uuid.UUID) ([]string, error)
	// Permissions reads without a lock.
	Permissions(ctx context.Context, orgID, userID uuid.UUID) ([]string, error)
}

// Identity returns the upstream IdP account linked to a user; empty strings when none.
type Identity interface {
	IDP(ctx context.Context, userID uuid.UUID) (issuer, subject string, err error)
}

// Enqueuer queues an outbox entry in the unit of work on ctx; outbox.Store is one.
type Enqueuer interface {
	Enqueue(ctx context.Context, e outbox.Entry) error
}

// Finisher attaches a completed connect to its target row, inside the unit of work Complete opens, and returns the target id.
type Finisher interface {
	Finish(ctx context.Context, c Connection) (uuid.UUID, error)
}
