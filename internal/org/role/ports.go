package role

import (
	"context"

	"github.com/google/uuid"

	"altalune.id/oagent/internal/kernel/audit"
	"altalune.id/oagent/internal/kernel/limits"
)

// Actors reads the permissions a person holds in an org; none outside their orgs.
type Actors interface {
	PermissionsIn(ctx context.Context, orgID, userID uuid.UUID) ([]string, error)
}

// Limits locks the org a create counts against and checks a count against its limit; both join the transaction on ctx.
type Limits interface {
	Lock(ctx context.Context, subs ...limits.Subject) error
	Check(ctx context.Context, key limits.Key, sub limits.Subject, used int64) error
}

// SystemOrg names the deployment's system org.
type SystemOrg interface {
	SystemOrgID(ctx context.Context) (uuid.UUID, error)
}

// Auditor records a role change; it joins the transaction on ctx.
type Auditor interface {
	Record(ctx context.Context, e audit.Event) error
}

// Grants rechecks the OAuth grants of an org; userID uuid.Nil rechecks every connected grant.
type Grants interface {
	RevokeLostAccess(ctx context.Context, orgID, userID uuid.UUID) error
}
