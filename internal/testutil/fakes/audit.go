package fakes

import (
	"context"
	"sync"

	"github.com/google/uuid"

	"altalune.id/oagent/internal/kernel/audit"
	"altalune.id/oagent/internal/kernel/session"
	"altalune.id/oagent/internal/kernel/tenant"
)

// Auditor is an audit port double: it records each event made inside a unit of work and refuses one made outside.
type Auditor struct {
	mu      sync.Mutex
	Err     error
	Events  []audit.Event
	Orgs    []tenant.Context
	Actors  []session.Principal
	Entries []audit.Entry
	Next    audit.Cursor
	Listed  []uuid.UUID
}

// Record keeps e and the tenant scope on ctx, or returns Err.
func (f *Auditor) Record(ctx context.Context, e audit.Event) error {
	if !InTx(ctx) {
		return &audit.NoUnitOfWorkError{Action: e.Action}
	}
	f.mu.Lock()
	defer f.mu.Unlock()
	if f.Err != nil {
		return f.Err
	}
	f.Events = append(f.Events, e)
	f.Orgs = append(f.Orgs, tenant.Peek(ctx))
	f.Actors = append(f.Actors, session.PrincipalFrom(ctx))
	return nil
}

// List returns Entries kept for orgID, as many as limit, ignoring the cursor, with Next as the next cursor.
func (f *Auditor) List(_ context.Context, orgID uuid.UUID, _ audit.Cursor, limit int) ([]audit.Entry, audit.Cursor, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.Listed = append(f.Listed, orgID)
	if f.Err != nil {
		return nil, audit.Cursor{}, f.Err
	}
	out := make([]audit.Entry, 0, len(f.Entries))
	for _, e := range f.Entries {
		if e.OrgID == orgID && len(out) < limit {
			out = append(out, e)
		}
	}
	return out, f.Next, nil
}

// Last returns the last recorded event, or the zero Event.
func (f *Auditor) Last() audit.Event {
	f.mu.Lock()
	defer f.mu.Unlock()
	if len(f.Events) == 0 {
		return audit.Event{}
	}
	return f.Events[len(f.Events)-1]
}
