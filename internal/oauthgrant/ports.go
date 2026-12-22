package oauthgrant

import (
	"context"
	"encoding/json"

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

// Releaser makes a target's last provider calls with a fresh access token before its refresh token is revoked.
type Releaser interface {
	// Snapshot returns what Release needs, read in the unit of work on ctx; nil means a plain revoke.
	Snapshot(ctx context.Context, t Target) (json.RawMessage, error)
	// Release runs once; its error is logged and never retried.
	Release(ctx context.Context, data json.RawMessage, accessToken string) error
}
