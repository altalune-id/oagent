package dataplane

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"strings"
	"time"

	"github.com/google/uuid"

	"altalune.id/oagent/apperror"
	"altalune.id/oagent/internal/run"
	"altalune.id/oagent/internal/widget"
	"altalune.id/oagent/scope"
)

// IdempotencyHeader carries the client's key for a POST it may retry.
const IdempotencyHeader = "Idempotency-Key"

const retryAfter = 2 * time.Second

var (
	errAgentNotFound = apperror.New(apperror.CodeAgentNotFound, "Agent not found")
	errRunnerFull    = apperror.New(apperror.CodeRunRuntimeUnavailable, "Every turn slot is busy; try again shortly")
	errNoRuntime     = apperror.New(apperror.CodeRunRuntimeUnavailable, "The agent runtime is not configured")
	errProjectBusy   = apperror.New(apperror.CodeRunRateLimited, "The project is running as many turns as it may; try again shortly")
	errNotPublished  = apperror.New(apperror.CodeAgentNeedsRepublish, "The agent has no published version; publish it before running it")
)

func forbidden(permission string) error {
	return apperror.New(apperror.CodeForbidden, "Missing permission "+permission).
		WithMeta(map[string]string{"permission": permission})
}

func (h *Handler) postRuns(d door) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		c, err := d.admit(r, scope.RunCreate)
		if err != nil {
			h.writeError(w, r, err)
			return
		}
		h.run(w, r, c)
	}
}

func (h *Handler) run(w http.ResponseWriter, r *http.Request, c caller) {
	limit := int64(maxBody)
	if c.threads.Kind == run.ThreadKindWidget {
		limit = maxVisitorBody
	}
	in, err := decodeInput(r, limit)
	if err != nil {
		h.writeError(w, r, err)
		return
	}
	if c.threads.Kind == run.ThreadKindWidget && len(in.MessageID) > widget.MaxMessageIDLen {
		h.writeError(w, r, invalid("messages.id", apperror.FieldTooLong))
		return
	}
	h.keepReading(w, r)
	if in.Resume != nil {
		stream, err := h.resume(c, in)
		if err != nil {
			h.writeError(w, r, err)
			return
		}
		h.relay(w, r, stream, in.ThreadID, h.filterFor(c))
		return
	}
	if err := h.refusePending(c, in); err != nil {
		h.writeError(w, r, err)
		return
	}
	stream, err := h.begin(c, r, in)
	if replay, ok := errors.AsType[*settledReplay](err); ok {
		if err := h.replay(c.ctx, w, in.ThreadID, replay.run.ThreadID, replay.run, h.filterFor(c)); err != nil {
			h.d.Log.WarnContext(r.Context(), "dataplane: replay", "err", err.Error())
		}
		return
	}
	if err != nil {
		h.writeError(w, r, err)
		return
	}
	h.relay(w, r, stream, in.ThreadID, h.filterFor(c))
}

func (h *Handler) begin(c caller, r *http.Request, in turnInput) (*run.Sink, error) {
	if c.draftBy == uuid.Nil {
		return h.start(c, r, in)
	}
	if err := h.d.Drafts.Pin(c.ctx, c.agent.ID, c.draftBy); err != nil {
		return nil, err
	}
	return h.open(c, in, "")
}

// NOTE: net/http clears the read deadline once the body hits EOF; this keeps a stream past ReadTimeout even if that changes.
func (h *Handler) keepReading(w http.ResponseWriter, r *http.Request) {
	if err := http.NewResponseController(w).SetReadDeadline(time.Time{}); err != nil && !errors.Is(err, http.ErrNotSupported) {
		h.d.Log.DebugContext(r.Context(), "dataplane: clear read deadline", "err", err.Error())
	}
}

func (h *Handler) relay(w http.ResponseWriter, r *http.Request, stream *run.Sink, threadID string, f Filter) {
	streamHeaders(w)
	if err := Relay(r.Context(), stream.Events(), NewSSEWriter(w), IDMap{ThreadID: threadID}, f); err != nil {
		h.d.Log.DebugContext(r.Context(), "dataplane: stream ended early; the run goes on", "err", err.Error())
	}
}

// NOTE: every refusal that needs no stored state comes before the first write, so a refused POST leaves no rows.
func (h *Handler) start(c caller, r *http.Request, in turnInput) (*run.Sink, error) {
	if c.agent.Draft {
		return nil, errNotPublished
	}
	key := r.Header.Get(IdempotencyHeader)
	if key != "" && !idPattern.MatchString(key) {
		return nil, invalid(IdempotencyHeader, apperror.FieldInvalidFormat)
	}
	if key != "" {
		if err := h.knownBeforeWriting(c, in, key); err != nil {
			return nil, err
		}
	}
	return h.open(c, in, key)
}

func (h *Handler) open(c caller, in turnInput, key string) (*run.Sink, error) {
	sink, threadID, msg, err := h.launch(c, in.ThreadID, func(speaker uuid.UUID) (run.Message, []run.Message, error) {
		msg, err := userMessage(in, speaker)
		if err == nil && key != "" {
			msg.ExternalMessageID, msg.RequestHash = run.IdempotencyPrefix+key, requestHash(in)
		}
		return msg, nil, err
	})
	if dup, ok := errors.AsType[*run.DuplicateMessageError](err); ok {
		return nil, h.duplicate(c.ctx, threadID, msg, dup)
	}
	return sink, err
}

type turnBuilder func(speaker uuid.UUID) (run.Message, []run.Message, error)

func (h *Handler) launch(
	c caller, externalKey string, build turnBuilder,
) (*run.Sink, uuid.UUID, run.Message, error) {
	var msg run.Message
	fail := func(threadID uuid.UUID, err error) (*run.Sink, uuid.UUID, run.Message, error) {
		return nil, threadID, msg, err
	}
	if !h.d.RuntimeReady() {
		return fail(uuid.Nil, retryLater(http.StatusServiceUnavailable, errNoRuntime))
	}
	if err := h.d.Rate.AllowFor(c.ctx, c.agent.ProjectID, c.threads.Visitor); err != nil {
		if limited, ok := errors.AsType[*run.RateLimitedError](err); ok {
			return fail(uuid.Nil, tooMany(limited.RetryAfter, err))
		}
		return fail(uuid.Nil, retryLater(http.StatusServiceUnavailable, err))
	}
	slot, ok := h.d.Runner.Reserve()
	if !ok {
		return fail(uuid.Nil, retryLater(http.StatusServiceUnavailable, errRunnerFull))
	}
	held := false
	defer func() {
		if !held {
			slot.Release()
		}
	}()
	endUser, err := h.d.EndUsers.Upsert(c.ctx, c.agent.ProjectID, c.actor)
	if err != nil {
		return fail(uuid.Nil, err)
	}
	thread, err := h.d.Store.UpsertThread(c.ctx, c.threads, c.agent.ProjectID, c.agent.ID, externalKey, endUser)
	if err != nil {
		return fail(uuid.Nil, err)
	}
	msg, history, err := build(endUser)
	if err != nil {
		return fail(thread.ID, err)
	}
	token := uuid.NewString()
	claim, _, err := h.d.Store.ClaimAndAppend(c.ctx, thread.ID, token, h.d.LeaseTTL, msg, c.quota, history...)
	switch {
	case err != nil:
		if capped, ok := errors.AsType[*run.DailyCapError](err); ok {
			return fail(thread.ID, tooMany(capped.RetryAfter, err))
		}
		return fail(thread.ID, err)
	case claim == run.LeaseLive:
		return fail(thread.ID, &run.InProgressError{})
	case claim == run.ProjectBusy:
		return fail(thread.ID, retryLater(http.StatusTooManyRequests, errProjectBusy))
	}
	sink := run.NewSink(run.SinkCapacity)
	held = true
	if err := h.d.Runner.RunHeld(slot, run.Kick{OrgID: c.agent.OrgID, ThreadID: thread.ID}, token, sink); err != nil {
		_ = h.d.Store.Release(context.WithoutCancel(c.ctx), thread.ID, token)
		return fail(thread.ID, retryLater(http.StatusServiceUnavailable, errRunnerFull))
	}
	return sink, thread.ID, msg, nil
}

// SECURITY: a read-only look for a retried request; a thread bound to another actor, or to none, reads as not found.
func (h *Handler) knownBeforeWriting(c caller, in turnInput, key string) error {
	thread, err := h.ownThread(c, in.ThreadID)
	if _, mismatch := errors.AsType[*run.ThreadActorMismatchError](err); !mismatch && run.IsThreadNotFoundError(err) {
		return nil
	}
	if err != nil {
		return err
	}
	return h.knownRequest(c.ctx, thread.ID, run.Message{ExternalMessageID: run.IdempotencyPrefix + key, RequestHash: requestHash(in)})
}

func userMessage(in turnInput, speaker uuid.UUID) (run.Message, error) {
	id := in.MessageID
	if id == "" {
		id = uuid.NewString()
	}
	body, err := json.Marshal(map[string]string{"id": id, "role": "user", "content": in.Text})
	if err != nil {
		return run.Message{}, err
	}
	return run.Message{Role: run.RoleUser, Body: body, SpeakerID: &speaker}, nil
}

func (h *Handler) knownRequest(ctx context.Context, threadID uuid.UUID, msg run.Message) error {
	known, err := h.d.Store.MessageByExternalID(ctx, threadID, msg.ExternalMessageID)
	if err != nil || known == nil {
		return err
	}
	return h.duplicate(ctx, threadID, msg, &run.DuplicateMessageError{Seq: known.Seq})
}

func (h *Handler) duplicate(ctx context.Context, threadID uuid.UUID, msg run.Message, _ *run.DuplicateMessageError) error {
	known, err := h.d.Store.MessageByExternalID(ctx, threadID, msg.ExternalMessageID)
	if err != nil {
		return err
	}
	if known != nil && !bytes.Equal(known.RequestHash, msg.RequestHash) {
		return &run.IdempotencyConflictError{}
	}
	key := strings.TrimPrefix(msg.ExternalMessageID, run.IdempotencyPrefix)
	r, err := h.d.Store.RunByIdempotencyKey(ctx, threadID, key)
	if err != nil {
		return err
	}
	if r == nil {
		return &run.InProgressError{}
	}
	if r.Status.Terminal() {
		return &settledReplay{run: r}
	}
	return &run.InProgressError{RunPublicID: r.PublicID}
}
