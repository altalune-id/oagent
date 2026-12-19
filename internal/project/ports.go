package project

import (
	"context"

	"github.com/google/uuid"

	"altalune.id/oagent/internal/kernel/limits"
)

// OrgRefs turns an org's public id into its id and back; ok is false for an unknown public id.
type OrgRefs interface {
	OrgID(ctx context.Context, publicID string) (id uuid.UUID, ok bool, err error)
	OrgPublicID(ctx context.Context, id uuid.UUID) (string, error)
}

// Limits locks the subject a create counts against and checks a count against its limit; both join the transaction on ctx.
type Limits interface {
	Lock(ctx context.Context, subs ...limits.Subject) error
	Check(ctx context.Context, key limits.Key, sub limits.Subject, used int64) error
}
