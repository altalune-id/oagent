package project

import (
	"context"

	"github.com/google/uuid"
)

// Store persists Project aggregates.
type Store interface {
	Reader
	Writer
}

// Reader reads Project aggregates; implementations may use a read replica.
type Reader interface {
	ByID(ctx context.Context, id uuid.UUID) (*Project, error)
	Resolve(ctx context.Context, publicID string) (Ref, error)
	BySlug(ctx context.Context, orgID uuid.UUID, slug string) (*Project, error)
	List(ctx context.Context, orgID uuid.UUID) ([]*Project, error)
	// Count counts orgID's projects.
	Count(ctx context.Context, orgID uuid.UUID) (int64, error)
}

// Writer writes Project aggregates.
type Writer interface {
	Save(ctx context.Context, p *Project) error
	// SetEnvironment writes only the environment tag of the project id.
	SetEnvironment(ctx context.Context, id uuid.UUID, env string) error
}
