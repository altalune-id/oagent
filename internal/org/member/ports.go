package member

import (
	"context"

	"github.com/google/uuid"

	"altalune.id/oagent/internal/kernel/audit"
	"altalune.id/oagent/internal/kernel/limits"
	"altalune.id/oagent/mailer"
)

// Sessions ends a person's sessions.
type Sessions interface {
	DeleteByUser(ctx context.Context, userID uuid.UUID) error
}

// PersonalKeys revokes the personal API keys a person owns in one org.
type PersonalKeys interface {
	RevokePersonalOf(ctx context.Context, orgID, userID uuid.UUID) (int, error)
}

// People looks up how to reach a person.
type People interface {
	Contact(ctx context.Context, userID uuid.UUID) (email, name string, err error)
}

// Orgs looks up an org's display name.
type Orgs interface {
	Name(ctx context.Context, orgID uuid.UUID) (string, error)
}

// Directory finds the person and org an operator names by email and public id.
type Directory interface {
	UserIDByEmail(ctx context.Context, email string) (uuid.UUID, error)
	UserPublicID(ctx context.Context, id uuid.UUID) (string, error)
	UserRef(ctx context.Context, id uuid.UUID) (publicID, email string, err error)
	OrgIDByPublicID(ctx context.Context, publicID string) (uuid.UUID, error)
}

// Mail queues an email; it joins the transaction on ctx.
type Mail interface {
	Enqueue(ctx context.Context, m mailer.Message) (uuid.UUID, error)
}

// Grants ends the OAuth grants a person can no longer hold in an org.
type Grants interface {
	RevokeLostAccess(ctx context.Context, orgID, userID uuid.UUID) error
}

// Effects are what a removal or role change does besides the membership row, inside the same transaction.
type Effects struct {
	Sessions Sessions
	Keys     PersonalKeys
	Grants   Grants
	People   People
	Orgs     Orgs
	Mail     Mail
	From     string
	BaseURL  string
}

// Refs turns org and user public ids into ids and back; ok is false for an unknown public id.
type Refs interface {
	OrgID(ctx context.Context, publicID string) (id uuid.UUID, ok bool, err error)
	UserID(ctx context.Context, publicID string) (id uuid.UUID, ok bool, err error)
	UserPublicID(ctx context.Context, id uuid.UUID) (string, error)
	RoleID(ctx context.Context, publicID string) (id, orgID uuid.UUID, ok bool, err error)
}

// Limits locks the subjects a join counts against and checks a count against its limit; both join the transaction on ctx.
type Limits interface {
	Lock(ctx context.Context, subs ...limits.Subject) error
	Check(ctx context.Context, key limits.Key, sub limits.Subject, used int64) error
}

// SystemOrg names the deployment's system org; boot adapts the org service to it.
type SystemOrg interface {
	SystemOrgID(ctx context.Context) (uuid.UUID, error)
}

// Auditor records a membership change; it joins the transaction on ctx.
type Auditor interface {
	Record(ctx context.Context, e audit.Event) error
}

// CustomRole is what a membership reads of a custom role.
type CustomRole struct {
	PublicID    string
	Name        string
	Permissions []string
}

// Roles reads a custom role of an org; HoldRole also locks it FOR SHARE until the transaction on ctx ends.
type Roles interface {
	Role(ctx context.Context, orgID, roleID uuid.UUID) (CustomRole, error)
	HoldRole(ctx context.Context, orgID, roleID uuid.UUID) (CustomRole, error)
}
