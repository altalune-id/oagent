package run

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/google/uuid"

	"altalune.id/oagent/internal/kernel/queue"
	"altalune.id/oagent/internal/kernel/tenant"
)

// CancelBroadcast tells every instance that a run was asked to stop.
//
//nolint:gochecknoglobals // the broadcast's fixed name and version.
var CancelBroadcast = queue.Broadcast{Name: "run.cancel", Version: 1}

// Broadcaster emits a notice to every running instance.
type Broadcaster interface {
	Emit(ctx context.Context, b queue.Broadcast, data any) error
}

type cancelNotice struct {
	OrgID uuid.UUID `json:"orgId"`
	RunID uuid.UUID `json:"runId"`
}

type liveTurn struct{ stop context.CancelCauseFunc }

// WithCancelBroadcast tells the other instances about a cancel through b; without it they see it at their next heartbeat.
func (s *Service) WithCancelBroadcast(b Broadcaster) *Service { s.broadcast = b; return s }

// Listeners implements queue.ListenerProvider.
func (s *Service) Listeners() []queue.Listener {
	return []queue.Listener{{Broadcast: CancelBroadcast, Handle: s.hearCancel}}
}

func (s *Service) register(ctx context.Context, runID uuid.UUID) (turnCtx context.Context, done func()) {
	ctx, stop := context.WithCancelCause(ctx)
	live := &liveTurn{stop: stop}
	s.live.Store(runID, live)
	return ctx, func() {
		s.live.CompareAndDelete(runID, live)
		stop(nil)
	}
}

func (s *Service) stopLive(runID uuid.UUID) {
	if v, ok := s.live.Load(runID); ok {
		if live, ok := v.(*liveTurn); ok {
			live.stop(ErrCancelRequested)
		}
	}
}

// NOTE: the flag is saved before this; a lost broadcast is caught by the turn's next heartbeat.
func (s *Service) signalCancel(ctx context.Context, orgID, runID uuid.UUID) {
	s.stopLive(runID)
	if s.broadcast == nil {
		return
	}
	if err := s.broadcast.Emit(ctx, CancelBroadcast, cancelNotice{OrgID: orgID, RunID: runID}); err != nil {
		s.log.WarnContext(ctx, "run: cancel broadcast", "err", err.Error())
	}
}

// SECURITY: the broadcast is a hint; only the run's saved cancel flag, read under its org, stops a turn.
func (s *Service) hearCancel(ctx context.Context, m queue.Message) error {
	n, err := queue.Decode[cancelNotice](m)
	if err != nil {
		return queue.Permanent(fmt.Errorf("run: decode cancel: %w", err))
	}
	if _, ok := s.live.Load(n.RunID); !ok {
		return nil
	}
	ctx = tenant.Into(ctx, tenant.Context{OrgID: n.OrgID})
	r, err := s.store.RunByID(ctx, n.RunID)
	if IsNotFoundError(err) {
		return nil
	}
	if err != nil {
		return fmt.Errorf("run: heard cancel: %w", err)
	}
	th, err := s.store.Thread(ctx, r.ThreadID)
	if err != nil {
		return fmt.Errorf("run: heard cancel: %w", err)
	}
	if th.CancelRequested {
		s.stopLive(n.RunID)
	}
	return nil
}

func cancelRequested(ctx context.Context) bool {
	return errors.Is(context.Cause(ctx), ErrCancelRequested)
}

// SECURITY: an approval whose calls never ran must not stay approved on a cancelled run; it expires, keeping its approver.
func (s *Service) cancelled(ctx context.Context, t *turn, u Usage) (*Run, error) {
	if a := t.approval; a != nil && a.Status == "approved" && voidable(a) {
		t.voidApproval = &a.ID
	}
	if err := t.run.Move(StatusCancelled, time.Now()); err != nil {
		return nil, s.errOrReport(ctx, "run: cancel", err)
	}
	return s.settle(ctx, t, u, nil, nil)
}
