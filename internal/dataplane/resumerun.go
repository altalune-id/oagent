package dataplane

import (
	"context"
	"errors"
	"net/http"

	"github.com/google/uuid"

	"altalune.id/oagent/apperror"
	"altalune.id/oagent/internal/approval"
	"altalune.id/oagent/internal/run"
	"altalune.id/oagent/scope"
)

// SECURITY: a thread is the caller's only when its bound actor is the caller's end user; any other thread reads as not found.
func (h *Handler) ownThread(c caller, externalKey string) (*run.Thread, error) {
	endUser, found, err := h.d.EndUsers.Find(c.ctx, c.agent.ProjectID, c.actor)
	if err != nil {
		return nil, err
	}
	thread, err := h.d.Store.ThreadByKey(c.ctx, c.threads, c.agent.ID, externalKey, endUser)
	if err != nil {
		return nil, err
	}
	// NOTE: a first request can commit its user and thread between the two reads, so an unknown user is looked up again.
	if !found {
		if endUser, found, err = h.d.EndUsers.Find(c.ctx, c.agent.ProjectID, c.actor); err != nil {
			return nil, err
		}
	}
	if !found || thread.ActorEndUserID != endUser {
		return nil, &run.ThreadActorMismatchError{ThreadID: thread.ID.String()}
	}
	return thread, nil
}

// NOTE: refusePending answers a POST with no resume on the caller's thread that waits on an approval with APR001, before any write.
func (h *Handler) refusePending(c caller, in turnInput) error {
	if h.d.Approvals == nil {
		return nil
	}
	thread, err := h.ownThread(c, in.ThreadID)
	if _, mismatch := errors.AsType[*run.ThreadActorMismatchError](err); mismatch || run.IsThreadNotFoundError(err) {
		return nil
	}
	if err != nil {
		return err
	}
	pending, err := h.d.Approvals.PendingForThread(c.ctx, thread.ID)
	if err != nil || pending == nil {
		return err
	}
	// SECURITY: a visitor who may not decide it is not told which approval it is.
	if c.threads.Kind == run.ThreadKindWidget && !scope.Grants(c.grants, scope.ApprovalDecide) {
		return &approval.PendingError{}
	}
	return &approval.PendingError{Approval: pending.PublicID}
}

// SECURITY: needs approval:decide and the bound actor; Reserve, lease, Decide with no kick, RunHeld: the POST streams its own run.
func (h *Handler) resume(c caller, in turnInput) (*run.Sink, error) {
	if h.d.Approvals == nil {
		return nil, invalid("resume", apperror.FieldNotAllowed)
	}
	if !scope.Grants(c.grants, scope.ApprovalDecide) {
		return nil, forbidden(scope.ApprovalDecide)
	}
	thread, err := h.ownThread(c, in.ThreadID)
	if err != nil {
		return nil, err
	}
	pending, err := h.d.Approvals.PendingForThread(c.ctx, thread.ID)
	if err != nil {
		return nil, err
	}
	if pending == nil {
		return nil, &approval.NotFoundError{}
	}
	open := pending.Open
	if c.threads.Kind == run.ThreadKindWidget {
		open = visitorIDs(c.threads.WidgetID, open)
	}
	decision, err := resumeAnswer(in.Resume, open)
	if err != nil {
		return nil, err
	}
	if !h.d.RuntimeReady() {
		return nil, retryLater(http.StatusServiceUnavailable, errNoRuntime)
	}
	slot, ok := h.d.Runner.Reserve()
	if !ok {
		return nil, retryLater(http.StatusServiceUnavailable, errRunnerFull)
	}
	held := false
	defer func() {
		if !held {
			slot.Release()
		}
	}()
	token := uuid.NewString()
	claim, err := h.d.Store.Claim(c.ctx, thread.ID, token, h.d.LeaseTTL)
	switch {
	case err != nil:
		return nil, err
	case claim == run.LeaseLive:
		return nil, &run.InProgressError{}
	case claim == run.ProjectBusy:
		return nil, retryLater(http.StatusTooManyRequests, errProjectBusy)
	}
	release := func() { _ = h.d.Store.Release(context.WithoutCancel(c.ctx), thread.ID, token) }
	visitor := uuid.Nil
	if c.threads.Kind == run.ThreadKindWidget {
		visitor = thread.ActorEndUserID
	}
	if err := h.d.Approvals.Decide(c.ctx, pending.ID, decision.Approved, decision.Text, visitor); err != nil {
		release()
		return nil, err
	}
	sink := run.NewSink(run.SinkCapacity)
	held = true
	if err := h.d.Runner.RunHeld(slot, run.Kick{OrgID: c.agent.OrgID, ThreadID: thread.ID}, token, sink); err != nil {
		release()
		return nil, retryLater(http.StatusServiceUnavailable, errRunnerFull)
	}
	return sink, nil
}
