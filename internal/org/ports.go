package org

import (
	"context"

	"github.com/google/uuid"

	"altalune.id/oagent/internal/kernel/audit"
	"altalune.id/oagent/internal/kernel/limits"
)

// MemberRoles returns a person's role in each org they belong to, keyed by org id; boot adapts member.Service to it.
type MemberRoles interface {
	Roles(ctx context.Context, userID uuid.UUID) (map[uuid.UUID]string, error)
}

// Limits locks the subjects a create counts against and checks a count against its limit; both join the transaction on ctx.
type Limits interface {
	Lock(ctx context.Context, subs ...limits.Subject) error
	Check(ctx context.Context, key limits.Key, sub limits.Subject, used int64) error
}

// Staff tells whether a person is staff, who are exempt from the user limits.
type Staff interface {
	IsStaff(ctx context.Context, userID uuid.UUID) (bool, error)
}

// Auditor records an org change, joining the transaction on ctx, and pages an org's activity newest first.
type Auditor interface {
	Record(ctx context.Context, e audit.Event) error
	List(ctx context.Context, orgID uuid.UUID, after audit.Cursor, limit int) ([]audit.Entry, audit.Cursor, error)
}
