package fakes

import (
	"context"
	"slices"
	"sync"
	"time"

	"github.com/google/uuid"

	"altalune.id/oagent/internal/widget"
)

// WidgetStore is a widget.Store double holding widgets in memory, one per agent.
type WidgetStore struct {
	mu      sync.Mutex
	widgets []widget.Widget
	Runs    int32
	revoked map[string]bool
}

// Revoked reports whether Revoke recorded the visitor.
func (f *WidgetStore) Revoked(_ context.Context, widgetID uuid.UUID, visitorHash string) (bool, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	return f.revoked[widgetID.String()+visitorHash], nil
}

// Revoke records a logged-out visitor of w.
func (f *WidgetStore) Revoke(_ context.Context, w *widget.Widget, visitorHash string, _ time.Time) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	if f.revoked == nil {
		f.revoked = map[string]bool{}
	}
	f.revoked[w.ID.String()+visitorHash] = true
	return nil
}

// Revocations is how many visitors are recorded as logged out.
func (f *WidgetStore) Revocations() int {
	f.mu.Lock()
	defer f.mu.Unlock()
	return len(f.revoked)
}

var _ widget.Store = (*WidgetStore)(nil)

// Now is the clock the usage day comes from.
func (f *WidgetStore) Now() time.Time { return time.Now().UTC() }

// All returns copies of the stored widgets.
func (f *WidgetStore) All() []*widget.Widget {
	f.mu.Lock()
	defer f.mu.Unlock()
	out := make([]*widget.Widget, len(f.widgets))
	for i := range f.widgets {
		w := f.widgets[i]
		out[i] = &w
	}
	return out
}

func (f *WidgetStore) find(match func(widget.Widget) bool) (*widget.Widget, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	i := slices.IndexFunc(f.widgets, match)
	if i < 0 {
		return nil, &widget.NotFoundError{}
	}
	w := f.widgets[i]
	return &w, nil
}

// ByID loads a widget by id.
func (f *WidgetStore) ByID(_ context.Context, id uuid.UUID) (*widget.Widget, error) {
	return f.find(func(w widget.Widget) bool { return w.ID == id })
}

// ByAgent loads an agent's widget.
func (f *WidgetStore) ByAgent(_ context.Context, agentID uuid.UUID) (*widget.Widget, error) {
	return f.find(func(w widget.Widget) bool { return w.AgentID == agentID })
}

// Resolve names the widget with publicID.
func (f *WidgetStore) Resolve(_ context.Context, publicID string) (widget.Ref, error) {
	w, err := f.find(func(w widget.Widget) bool { return w.PublicID == publicID })
	if err != nil {
		return widget.Ref{}, err
	}
	return widget.Ref{ID: w.ID, OrgID: w.OrgID, ProjectID: w.ProjectID, AgentID: w.AgentID}, nil
}

// Usage returns today's UTC day and Runs.
func (f *WidgetStore) Usage(context.Context, uuid.UUID) (time.Time, int32, error) {
	return f.Now().Truncate(24 * time.Hour), f.Runs, nil
}

// LockForUpdate loads a widget by id.
func (f *WidgetStore) LockForUpdate(ctx context.Context, id uuid.UUID) (*widget.Widget, error) {
	return f.ByID(ctx, id)
}

// Insert adds w, refusing a second widget for its agent.
func (f *WidgetStore) Insert(_ context.Context, w *widget.Widget) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	if slices.ContainsFunc(f.widgets, func(o widget.Widget) bool { return o.AgentID == w.AgentID }) {
		return &widget.AlreadyExistsError{}
	}
	f.widgets = append(f.widgets, *w)
	return nil
}

// Update replaces the stored settings, never the epoch.
func (f *WidgetStore) Update(_ context.Context, w *widget.Widget) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	i := slices.IndexFunc(f.widgets, func(o widget.Widget) bool { return o.ID == w.ID })
	if i < 0 {
		return &widget.NotFoundError{}
	}
	epoch := f.widgets[i].TokenEpoch
	f.widgets[i] = *w
	f.widgets[i].TokenEpoch = epoch
	return nil
}

// Delete removes a widget.
func (f *WidgetStore) Delete(_ context.Context, id uuid.UUID) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	n := len(f.widgets)
	f.widgets = slices.DeleteFunc(f.widgets, func(w widget.Widget) bool { return w.ID == id })
	if len(f.widgets) == n {
		return &widget.NotFoundError{}
	}
	return nil
}

// BumpEpoch raises a widget's token epoch by one.
func (f *WidgetStore) BumpEpoch(_ context.Context, id uuid.UUID, now time.Time) (*widget.Widget, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	i := slices.IndexFunc(f.widgets, func(o widget.Widget) bool { return o.ID == id })
	if i < 0 {
		return nil, &widget.NotFoundError{}
	}
	f.widgets[i].TokenEpoch++
	f.widgets[i].UpdatedAt = now
	w := f.widgets[i]
	return &w, nil
}

// WidgetAgents is a widget.Agents double for one agent.
type WidgetAgents struct {
	Ref       widget.AgentRef
	Public    string
	Published bool
	CostCents int32
}

var _ widget.Agents = (*WidgetAgents)(nil)

// Resolve answers Public with Ref.
func (f *WidgetAgents) Resolve(_ context.Context, publicID string) (widget.AgentRef, bool, error) {
	if publicID != f.Public || publicID == "" {
		return widget.AgentRef{}, false, nil
	}
	return f.Ref, true, nil
}

// PublicID names the agent.
func (f *WidgetAgents) PublicID(context.Context, uuid.UUID) (string, error) { return f.Public, nil }

// CostLimit reports the published version's cost limit.
func (f *WidgetAgents) CostLimit(context.Context, uuid.UUID) (published bool, cents int32, err error) {
	return f.Published, f.CostCents, nil
}
