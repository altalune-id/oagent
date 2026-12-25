package widget

import (
	"context"
	"time"

	"github.com/google/uuid"
)

// Store persists Widget aggregates.
type Store interface {
	Reader
	Writer
}

// Reader reads Widget aggregates.
type Reader interface {
	ByID(ctx context.Context, id uuid.UUID) (*Widget, error)
	ByAgent(ctx context.Context, agentID uuid.UUID) (*Widget, error)
	Resolve(ctx context.Context, publicID string) (Ref, error)
	// Revoked reports whether the visitor with visitorHash logged out of the widget, read from the primary.
	Revoked(ctx context.Context, widgetID uuid.UUID, visitorHash string) (bool, error)
	// Usage returns the current UTC day and the runs counted for the widget on it.
	Usage(ctx context.Context, id uuid.UUID) (day time.Time, runs int32, err error)
}

// Writer writes Widget aggregates; LockForUpdate needs a unit of work on ctx and holds its lock until it ends.
type Writer interface {
	LockForUpdate(ctx context.Context, id uuid.UUID) (*Widget, error)
	// Insert adds a widget; an agent that has one already is an *AlreadyExistsError.
	Insert(ctx context.Context, w *Widget) error
	// Update writes the settings, never the token epoch.
	Update(ctx context.Context, w *Widget) error
	Delete(ctx context.Context, id uuid.UUID) error
	// Revoke records that the visitor with visitorHash logged out of w; a repeat changes nothing.
	Revoke(ctx context.Context, w *Widget, visitorHash string, now time.Time) error
	// BumpEpoch raises the token epoch by one in a single statement and returns the widget.
	BumpEpoch(ctx context.Context, id uuid.UUID, now time.Time) (*Widget, error)
}
