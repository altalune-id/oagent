package dataplane

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"strings"
	"time"

	"github.com/google/uuid"

	"altalune.id/oagent/apperror"
	"altalune.id/oagent/internal/kernel/authz"
	"altalune.id/oagent/internal/kernel/runtime"
	"altalune.id/oagent/internal/kernel/session"
	"altalune.id/oagent/internal/kernel/tenant"
	"altalune.id/oagent/internal/run"
	"altalune.id/oagent/scope"
)

// RunIDHeader names the run behind an OpenAI-compatible answer.
const RunIDHeader = "Oagent-Run-Id"

const (
	retryHeader = "x-should-retry"
	cancelPoll  = 100 * time.Millisecond
	// NOTE: how long a cut stream's run is still chased once nothing else would end the wait.
	cancelFor = 30 * time.Second
)

var (
	errRunFailed     = apperror.New(apperror.CodeRunRuntimeFailed, "The run failed")
	errNeedsApproval = apperror.New(apperror.CodeApprovalPending,
		"The run needed an approval, which this endpoint cannot ask for, so it was cancelled")
)

func (h *Handler) listModels(d keyDoor) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		list, err := h.models(d, r)
		if err != nil {
			h.writeChatError(w, r, err)
			return
		}
		writeJSON(w, http.StatusOK, list)
	}
}

func (h *Handler) models(d keyDoor, r *http.Request) (modelList, error) {
	list := modelList{Object: "list", Data: []chatModel{}}
	p, err := d.h.authenticateKey(r)
	if err != nil {
		return list, err
	}
	if !scope.Grants(p.Scopes, scope.RunCreate) {
		return list, forbidden(scope.RunCreate)
	}
	ctx := tenant.Into(session.PrincipalInto(r.Context(), p), tenant.Context{OrgID: p.ActiveOrgID})
	agents, err := h.d.Agents.Listed(ctx)
	if err != nil {
		return list, err
	}
	for _, a := range agents {
		if authz.ReachResource(ctx, p.ActiveOrgID, a.ProjectID, a.ID) {
			list.Data = append(list.Data, chatModel{ID: a.PublicID, Object: "model", Created: a.CreatedAt.Unix(), OwnedBy: "oagent"})
		}
	}
	return list, nil
}

func (h *Handler) postCompletion(d keyDoor) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		if err := h.complete(d, w, r); err != nil {
			h.writeChatError(w, r, err)
		}
	}
}

// NOTE: the model is in the body, so unlike keyDoor.admit the body is read between the key check and the agent check.
func (h *Handler) openaiDoor(d keyDoor, r *http.Request) (c caller, in chatRequest, t chatTurn, err error) {
	p, err := h.authenticateKey(r)
	if err != nil {
		return caller{}, in, t, err
	}
	if in, err = decodeChat(r); err != nil {
		return caller{}, in, t, err
	}
	if c, err = d.as(r, p, scope.RunCreate, in.Model); err != nil {
		return caller{}, in, t, err
	}
	c.threads = run.ThreadScope{Kind: run.ThreadKindOpenAI}
	// SECURITY: a client that sends the key believes a repeat is safe; here it would run the tools again.
	if r.Header.Get(IdempotencyHeader) != "" {
		return caller{}, in, t, invalid(IdempotencyHeader, apperror.FieldNotAllowed)
	}
	if field := in.refused(); field != "" {
		return caller{}, in, t, invalid(field, apperror.FieldNotAllowed)
	}
	if t, err = in.turn(); err != nil {
		return caller{}, in, t, err
	}
	if c.agent.Draft {
		return caller{}, in, t, errNotPublished
	}
	return c, in, t, nil
}

// NOTE: an error returned here has not been written; a failure after the run starts is written inside.
func (h *Handler) complete(d keyDoor, w http.ResponseWriter, r *http.Request) error {
	c, in, t, err := h.openaiDoor(d, r)
	if err != nil {
		return err
	}
	h.keepReading(w, r)
	stream, threadID, _, err := h.launch(c, uuid.NewString(), t.messages)
	if err != nil {
		return err
	}
	reply := &chatStream{
		h: h, ctx: context.WithoutCancel(c.ctx), w: w, sse: NewSSEWriter(w), threadID: threadID, streamed: in.Stream,
		model: in.Model, usage: in.StreamOptions != nil && in.StreamOptions.IncludeUsage, created: time.Now().Unix(),
	}
	err = Relay(r.Context(), stream.Events(), reply, IDMap{}, h.filterFor(c))
	switch {
	case err != nil:
		h.abandonRun(c.ctx, threadID, stream)
		h.d.Log.DebugContext(r.Context(), "dataplane: completion cancelled", "err", err.Error())
	case stream.Detached():
		// NOTE: events were dropped, so the text is not the whole answer even if the run completes.
		h.abandonRun(c.ctx, threadID, stream)
		reply.name()
		reply.fail(r, errRunFailed)
	default:
		reply.finish(r)
	}
	return nil
}

// NOTE: the turn may not have written the run row yet when the client leaves, so this retries on the tick.
func (h *Handler) abandonRun(ctx context.Context, threadID uuid.UUID, stream *run.Sink) {
	ctx = context.WithoutCancel(ctx)
	tick := time.NewTicker(cancelPoll)
	defer tick.Stop()
	events, closed := stream.Events(), false
	var giveUp <-chan time.Time
	for {
		r, err := h.d.Store.LatestRun(ctx, threadID)
		if err == nil && r != nil {
			err = h.d.Canceller.Cancel(ctx, r.ID)
		}
		if err != nil {
			h.d.Log.WarnContext(ctx, "dataplane: cancel abandoned run", "err", err.Error())
		}
		// NOTE: a closed stream means the turn ended, except a detached one, whose run goes on.
		if (err == nil && r != nil) || (closed && !stream.Detached()) {
			return
		}
		if closed && giveUp == nil {
			giveUp = time.After(cancelFor)
		}
		for waiting := true; waiting; {
			select {
			case _, ok := <-events:
				if !ok {
					events, closed, waiting = nil, true, false
				}
			case <-tick.C:
				waiting = false
			case <-giveUp:
				return
			}
		}
	}
}

func (t chatTurn) messages(speaker uuid.UUID) (question run.Message, history []run.Message, err error) {
	message := func(role run.Role, text string) (run.Message, error) {
		body, err := json.Marshal(map[string]string{"id": uuid.NewString(), "role": string(role), "content": text})
		if err != nil {
			return run.Message{}, err
		}
		m := run.Message{Role: role, Body: body}
		if role == run.RoleUser {
			m.SpeakerID = &speaker
		}
		return m, nil
	}
	history = make([]run.Message, 0, len(t.history))
	for _, h := range t.history {
		m, err := message(run.Role(h.role), h.text)
		if err != nil {
			return run.Message{}, nil, err
		}
		history = append(history, m)
	}
	question, err = message(run.RoleUser, t.question)
	return question, history, err
}

type chatStream struct {
	h        *Handler
	ctx      context.Context
	w        http.ResponseWriter
	sse      *SSEWriter
	threadID uuid.UUID
	streamed bool
	usage    bool
	model    string
	created  int64

	committed bool
	runID     string
	message   string
	text      strings.Builder
}

// Event implements EventWriter; tool calls and the run's own ending are never passed on.
func (s *chatStream) Event(e runtime.Event) error {
	content, ok := e.(*runtime.TextMessageContent)
	if !ok || content.Delta == "" {
		return nil
	}
	delta := content.Delta
	if s.message != "" && s.message != content.MessageID {
		delta = "\n\n" + delta
	}
	s.message = content.MessageID
	if !s.streamed {
		s.text.WriteString(delta)
		return nil
	}
	if err := s.commit(); err != nil {
		return err
	}
	return s.chunk(chatChoice{Delta: &chatDelta{Content: &delta}}, nil)
}

// Ping implements EventWriter.
func (s *chatStream) Ping() error {
	if !s.streamed {
		return nil
	}
	if err := s.commit(); err != nil {
		return err
	}
	return s.sse.Ping()
}

func (s *chatStream) name() {
	if s.runID != "" {
		return
	}
	r, err := s.h.d.Store.LatestRun(s.ctx, s.threadID)
	if err != nil {
		s.h.d.Log.WarnContext(s.ctx, "dataplane: run of a completion", "err", err.Error())
	}
	if r != nil {
		s.runID = r.PublicID
		s.w.Header().Set(RunIDHeader, r.PublicID)
	}
}

// NOTE: the status line waits for the first byte, so a run that fails before it still answers with an HTTP error.
func (s *chatStream) commit() error {
	if s.committed {
		return nil
	}
	s.name()
	s.committed = true
	s.w.Header().Set(retryHeader, "false")
	streamHeaders(s.w)
	empty := ""
	return s.chunk(chatChoice{Delta: &chatDelta{Role: "assistant", Content: &empty}}, nil)
}

func (s *chatStream) completion(object string) chatCompletion {
	return chatCompletion{
		ID: "chatcmpl-" + s.runID, Object: object, Created: s.created, Model: s.model, Choices: []chatChoice{},
	}
}

func (s *chatStream) chunk(choice chatChoice, usage *chatUsage) error {
	c := s.completion("chat.completion.chunk")
	if usage == nil {
		c.Choices = append(c.Choices, choice)
	}
	c.Usage = usage
	return s.data(c)
}

func (s *chatStream) data(v any) error {
	raw, err := json.Marshal(v)
	if err != nil {
		return err
	}
	return s.sse.write([]byte("data: " + string(raw) + "\n\n"))
}

func (s *chatStream) finish(r *http.Request) {
	s.name()
	done, err := s.h.d.Store.LatestRun(s.ctx, s.threadID)
	if err != nil {
		s.fail(r, err)
		return
	}
	reason, err := finishReason(done)
	if err != nil {
		s.fail(r, err)
		return
	}
	if s.streamed {
		err = s.end(done, reason)
	} else {
		c := s.completion("chat.completion")
		c.Choices = append(c.Choices, chatChoice{Message: &chatReply{Role: "assistant", Content: s.text.String()}, FinishReason: &reason})
		c.Usage = usageOf(done.Usage)
		// NOTE: the server's write timeout runs from the request, and a turn can outlast it.
		if derr := s.sse.rc.SetWriteDeadline(time.Now().Add(writeTimeout)); derr != nil && !errors.Is(derr, http.ErrNotSupported) {
			err = derr
		}
		s.w.Header().Set(retryHeader, "false")
		writeJSON(s.w, http.StatusOK, c)
	}
	if err != nil {
		s.h.d.Log.DebugContext(r.Context(), "dataplane: completion not delivered", "err", err.Error())
	}
}

func (s *chatStream) end(done *run.Run, reason string) error {
	if err := s.commit(); err != nil {
		return err
	}
	if err := s.chunk(chatChoice{Delta: &chatDelta{}, FinishReason: &reason}, nil); err != nil {
		return err
	}
	if s.usage {
		if err := s.chunk(chatChoice{}, usageOf(done.Usage)); err != nil {
			return err
		}
	}
	return s.sse.write([]byte("data: [DONE]\n\n"))
}

// SECURITY: the run's own error code and message never reach the client.
func finishReason(r *run.Run) (string, error) {
	switch {
	case r == nil:
		return "", errRunFailed
	case r.Status == run.StatusCompleted:
		return "stop", nil
	case r.Status == run.StatusLimitReached:
		return "length", nil
	case r.Status == run.StatusCancelled && r.ErrorCode == string(apperror.CodeApprovalPending):
		return "", withStatus(http.StatusUnprocessableEntity, errNeedsApproval)
	}
	return "", errRunFailed
}

func (s *chatStream) fail(r *http.Request, err error) {
	if se := (*statusError)(nil); !errors.As(err, &se) {
		err = withStatus(http.StatusInternalServerError, err)
	}
	if !s.committed {
		if derr := s.sse.rc.SetWriteDeadline(time.Now().Add(writeTimeout)); derr != nil && !errors.Is(derr, http.ErrNotSupported) {
			s.h.d.Log.DebugContext(r.Context(), "dataplane: write deadline", "err", derr.Error())
		}
		s.w.Header().Set(retryHeader, "false")
		s.h.writeChatError(s.w, r, err)
		return
	}
	_, ae, _ := s.h.failure(s.w, r, err)
	if werr := s.data(chatErrorEnvelope{Error: chatError{Message: ae.Message(), Type: "server_error", Code: string(ae.Code())}}); werr != nil {
		s.h.d.Log.DebugContext(r.Context(), "dataplane: completion error not delivered", "err", werr.Error())
	}
}

func (h *Handler) writeChatError(w http.ResponseWriter, r *http.Request, err error) {
	status, ae, _ := h.failure(w, r, err)
	// NOTE: an OpenAI SDK retries these on its own; without a Retry-After no retry fixes them.
	retried := status == http.StatusRequestTimeout || status == http.StatusConflict || status >= http.StatusInternalServerError
	if retried && w.Header().Get("Retry-After") == "" {
		w.Header().Set(retryHeader, "false")
	}
	out := chatError{Message: ae.Message(), Type: errorType(status), Code: string(ae.Code())}
	if field := ae.Meta()["field"]; field != "" {
		out.Param = &field
	}
	writeJSON(w, status, chatErrorEnvelope{Error: out})
}

func errorType(status int) string {
	switch {
	case status == http.StatusUnauthorized:
		return "authentication_error"
	case status == http.StatusForbidden:
		return "permission_error"
	case status == http.StatusNotFound:
		return "not_found_error"
	case status == http.StatusConflict:
		return "conflict_error"
	case status == http.StatusTooManyRequests:
		return "rate_limit_error"
	case status >= http.StatusInternalServerError:
		return "server_error"
	}
	return "invalid_request_error"
}

func usageOf(u run.Usage) *chatUsage {
	out := &chatUsage{
		PromptTokens:     u.InputTokens + u.CacheReadTokens + u.CacheWriteTokens,
		CompletionTokens: u.OutputTokens,
	}
	out.TotalTokens = out.PromptTokens + out.CompletionTokens
	out.PromptTokensDetails.CachedTokens = u.CacheReadTokens
	return out
}
