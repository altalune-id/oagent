package admin

import (
	"context"

	"github.com/google/uuid"

	"altalune.id/oagent/internal/kernel/audit"
	"altalune.id/oagent/internal/kernel/limits"
	"altalune.id/oagent/internal/kernel/session"
	"altalune.id/oagent/internal/org"
	"altalune.id/oagent/internal/org/member"
	"altalune.id/oagent/mailer"
)

// Limits reads and edits plan values and overrides.
type Limits interface {
	Default(key limits.Key) (int64, error)
	Effective(ctx context.Context, key limits.Key, sub limits.Subject) (int64, error)
	SetPlan(ctx context.Context, plan string, key limits.Key, value int64, by uuid.UUID) error
	ClearPlan(ctx context.Context, plan string, key limits.Key) error
	SetOverride(ctx context.Context, sub limits.Subject, key limits.Key, value int64, by uuid.UUID) error
	ClearOverride(ctx context.Context, sub limits.Subject, key limits.Key) error
	ListPlan(ctx context.Context, plan string) ([]limits.PlanEntry, error)
	ListOverrides(ctx context.Context) ([]limits.Override, error)
}

// Refs turns org, user and project public ids into ids and back; ok is false for an unknown public id.
type Refs interface {
	OrgID(ctx context.Context, publicID string) (id uuid.UUID, ok bool, err error)
	UserID(ctx context.Context, publicID string) (id uuid.UUID, ok bool, err error)
	ProjectID(ctx context.Context, publicID string) (id, orgID uuid.UUID, ok bool, err error)
	OrgPublicID(ctx context.Context, id uuid.UUID) (string, error)
	UserPublicID(ctx context.Context, id uuid.UUID) (string, error)
	ProjectPublicID(ctx context.Context, id uuid.UUID) (string, error)
	// SubjectName names a limit subject for people: an org's or project's name, a user's email.
	SubjectName(ctx context.Context, sub limits.Subject) (string, error)
}

// Auditor records a platform change; it joins the transaction on ctx.
type Auditor interface {
	Record(ctx context.Context, e audit.Event) error
}

// SystemOrg names the deployment's system org, where platform changes are recorded.
type SystemOrg interface {
	SystemOrgID(ctx context.Context) (uuid.UUID, error)
}

// Sessions loads and rewrites a session in the unit of work on ctx, and ends every session of a person.
type Sessions interface {
	LoadForUpdate(ctx context.Context, sid string) (session.Principal, bool, error)
	Update(ctx context.Context, sid string, p session.Principal) error
	DeleteByUser(ctx context.Context, userID uuid.UUID) error
}

// SupportEnder ends session sid's visit seen in its own unit of work, recording support.exited with cause.
type SupportEnder interface {
	EndSupport(ctx context.Context, sid string, seen *session.Support, cause string) (bool, error)
}

// Memberships lists a person's memberships and an org's members.
type Memberships interface {
	ListByUser(ctx context.Context, userID uuid.UUID) ([]*member.Membership, error)
	List(ctx context.Context, orgID uuid.UUID) ([]member.Member, error)
}

// Orgs loads an org by id.
type Orgs interface {
	Get(ctx context.Context, id uuid.UUID) (*org.Org, error)
}

// Mail queues an email; it joins the transaction on ctx.
type Mail interface {
	Enqueue(ctx context.Context, m mailer.Message) (uuid.UUID, error)
}
