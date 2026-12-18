package role

import (
	"context"

	"github.com/google/uuid"
)

// Store persists roles; every call joins the transaction on ctx and runs under the org's tenant scope.
type Store interface {
	Save(ctx context.Context, r *Role) error
	Update(ctx context.Context, r *Role) error
	Delete(ctx context.Context, orgID, id uuid.UUID) error
	Find(ctx context.Context, orgID, id uuid.UUID) (*Role, error)
	// Lock returns orgID's role id locked FOR UPDATE when exclusive, else FOR SHARE, until the transaction on ctx ends; it fails outside one.
	Lock(ctx context.Context, orgID, id uuid.UUID, exclusive bool) (*Role, error)
	List(ctx context.Context, orgID uuid.UUID) ([]Listed, error)
	Count(ctx context.Context, orgID uuid.UUID) (int64, error)
	CountHolders(ctx context.Context, orgID, id uuid.UUID) (int64, error)
	// Resolve finds a role and its org by public id, whatever the scope on ctx.
	Resolve(ctx context.Context, publicID string) (id, orgID uuid.UUID, err error)
}
