package oauthgrant

import (
	"context"
	"time"

	"github.com/google/uuid"
)

// Store persists pending authorizations and grants; the lock methods need a unit of work on ctx and hold their lock until it ends.
type Store interface {
	SavePending(ctx context.Context, p *Pending) error
	SweepPending(ctx context.Context, now time.Time) error
	ResolvePending(ctx context.Context, stateHash []byte) (id, orgID uuid.UUID, returnPath string, err error)
	TakePending(ctx context.Context, id uuid.UUID) (*Pending, error)
	ByTarget(ctx context.Context, t Target) (*Grant, error)
	LockByTarget(ctx context.Context, t Target) (*Grant, error)
	LockConnected(ctx context.Context, orgID, userID uuid.UUID) ([]*Grant, error)
	Save(ctx context.Context, g *Grant) error
	Delete(ctx context.Context, id uuid.UUID) error
}
