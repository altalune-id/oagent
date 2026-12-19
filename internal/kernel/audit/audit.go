// Package audit records who did what in an org, in the same transaction as the change it describes.
package audit

import (
	"time"

	"github.com/google/uuid"

	"altalune.id/oagent/internal/kernel/session"
)

// ActorKind names who acted.
type ActorKind string

// The actor kinds.
const (
	ActorUser   ActorKind = "user"
	ActorStaff  ActorKind = "staff"
	ActorAPIKey ActorKind = "api_key"
	ActorSystem ActorKind = "system"
)

// Event is what a caller records; the actor and request come from ctx.
type Event struct {
	OrgID      uuid.UUID
	ProjectID  uuid.UUID
	Action     string
	TargetKind string
	TargetID   string
	Reason     string
	Detail     map[string]string
}

// Entry is one recorded event; ActorPublicID is the user's public id or the key's hint.
type Entry struct {
	Event
	PublicID        string
	ProjectPublicID string
	ActorKind       ActorKind
	ActorID         uuid.UUID
	ActorPublicID   string
	ActorEmail      string
	RequestID       string
	OccurredAt      time.Time
}

// NoUnitOfWorkError refuses a Record made outside a transaction, where the row could commit without its change.
type NoUnitOfWorkError struct{ Action string }

func (e *NoUnitOfWorkError) Error() string {
	return "audit: " + e.Action + " recorded outside a unit of work"
}

func actorOf(p session.Principal) (ActorKind, uuid.UUID, string) {
	if p.KeyID != uuid.Nil {
		return ActorAPIKey, p.KeyID, ""
	}
	if p.IsPerson() && p.Support != nil {
		return ActorStaff, p.UserID, p.Email
	}
	if p.IsPerson() {
		return ActorUser, p.UserID, p.Email
	}
	return ActorSystem, uuid.Nil, ""
}
