package dataplane

import (
	"context"
	"encoding/json"
	"slices"

	"github.com/google/uuid"

	"altalune.id/oagent/internal/kernel/runtime"
	"altalune.id/oagent/internal/kernel/toolcard"
	"altalune.id/oagent/internal/run"
	"altalune.id/oagent/scope"
)

const (
	toolRunning = "running"
	toolDone    = "done"
	toolFailed  = "failed"
	// NOTE: the visitor's own refusal, apart from every other failure.
	toolDeclined = "declined"

	// NOTE: what the runtime stores for a call a person declined with no note of their own.
	declinedResult = "DENIED: rejected"

	textRunFailed = "The run failed."
)

type toolState struct {
	State string `json:"state"`
	Label string `json:"label"`
}

// SECURITY: everything a visitor learns of a tool call; never its name, arguments, result or error.
func toolView(label run.ToolLabel, state string) toolState {
	switch state {
	case toolRunning:
		return toolState{State: state, Label: label.Running}
	case toolDone:
		return toolState{State: state, Label: label.Done}
	}
	return toolState{State: state}
}

// NOTE: AG-UI tool content is a string, so the state travels as JSON inside one.
func (s toolState) content() json.RawMessage {
	inner, _ := json.Marshal(s)
	raw, _ := json.Marshal(string(inner))
	return raw
}

// NOTE: labels come from the run's own agent version; a failed load only costs the labels.
func (h *Handler) labelsOf(ctx context.Context, r *run.Run) map[string]run.ToolLabel {
	if h.d.Details == nil {
		return nil
	}
	labels, err := h.d.Details.ToolLabels(ctx, r.AgentVersionID)
	if err != nil {
		h.d.Log.WarnContext(ctx, "dataplane: tool labels", "run", r.PublicID, "err", err.Error())
	}
	return labels
}

func endedAs(result string, failed bool) string {
	switch {
	case result == declinedResult:
		return toolDeclined
	case failed:
		return toolFailed
	}
	return toolDone
}

// SECURITY: an allow list: a result is held until its checkpoint says how the call ended, and errors lose their internal codes.
type widgetFilter struct {
	labels func(runID string) map[string]run.ToolLabel
	names  map[string]string
	known  map[string]run.ToolLabel
	held   []*runtime.ToolCallResult
	// settled loads how the calls a run already checkpointed ended, by call id.
	settled func(runID string) map[string]endedCall
	ended   map[string]endedCall
	// cards loads the run's card templates, by tool name.
	cards     func(runID string) map[string]toolcard.Template
	templates map[string]toolcard.Template
	// decides is whether the visitor may be shown an approval.
	decides bool
	widget  uuid.UUID
}

func (h *Handler) filterFor(c caller) Filter {
	if c.threads.Kind != run.ThreadKindWidget {
		return nil
	}
	// NOTE: the labels, cards and results of a stream read its run once.
	found := map[string]*run.Run{}
	runOf := func(runID string) *run.Run {
		if r := found[runID]; r != nil {
			return r
		}
		r, err := h.d.Store.RunByPublicID(c.ctx, runID)
		if err != nil {
			h.d.Log.WarnContext(c.ctx, "dataplane: tool labels", "run", runID, "err", err.Error())
			return nil
		}
		found[runID] = r
		return r
	}
	return &widgetFilter{
		names: map[string]string{}, decides: scope.Grants(c.grants, scope.ApprovalDecide), widget: c.threads.WidgetID,
		labels: func(runID string) map[string]run.ToolLabel {
			if r := runOf(runID); r != nil {
				return h.labelsOf(c.ctx, r)
			}
			return nil
		},
		cards: func(runID string) map[string]toolcard.Template {
			if r := runOf(runID); r != nil {
				return h.cardsOf(c.ctx, r, restricted(c.threads))
			}
			return nil
		},
		settled: func(runID string) map[string]endedCall {
			if r := runOf(runID); r != nil {
				return h.settledCalls(c.ctx, r)
			}
			return nil
		},
	}
}

// NOTE: endedCall is how a checkpointed call ended, and its stored result.
type endedCall struct {
	state  string
	result json.RawMessage
}

func (h *Handler) settledCalls(ctx context.Context, r *run.Run) map[string]endedCall {
	stored, err := h.d.Store.StoredResults(ctx, r.ID)
	if err != nil {
		h.d.Log.WarnContext(ctx, "dataplane: stored results", "run", r.PublicID, "err", err.Error())
	}
	out := make(map[string]endedCall, len(stored))
	for _, sr := range stored {
		var sm storedMessage
		if json.Unmarshal(sr.Body, &sm) != nil {
			continue
		}
		text, _ := textOf(sm.Content)
		out[sr.ToolUseID] = endedCall{state: endedAs(text, len(sm.Error) > 0), result: sm.Result}
	}
	return out
}

// Filter implements Filter.
func (f *widgetFilter) Filter(e runtime.Event) []runtime.Event {
	switch ev := e.(type) {
	case *runtime.RunStarted:
		f.known = f.labels(ev.RunID)
		if f.settled != nil {
			f.ended = f.settled(ev.RunID)
		}
		if f.cards != nil {
			f.templates = f.cards(ev.RunID)
		}
		return []runtime.Event{ev}
	case *runtime.ToolCallStart:
		f.names[ev.ToolCallID] = ev.ToolCallName
		cp := *ev
		cp.ToolCallName = toolView(f.known[ev.ToolCallName], toolRunning).Label
		cp.ToolCallID, cp.ParentMessageID = f.id(ev.ToolCallID), f.id(ev.ParentMessageID)
		return []runtime.Event{&cp}
	case *runtime.ToolCallEnd:
		cp := *ev
		cp.ToolCallID = f.id(ev.ToolCallID)
		return []runtime.Event{&cp}
	case *runtime.ToolCallResult:
		f.held = append(f.held, ev)
		// NOTE: a call that already checkpointed is played again without one, so it is sent as it ended.
		if call, ok := f.ended[ev.ToolCallID]; ok {
			return f.release(ev.ToolCallID, call.state, call.result)
		}
	case *runtime.Checkpoint:
		var res struct {
			Status  string `json:"status"`
			Content []struct {
				Text string `json:"text"`
			} `json:"content"`
		}
		ok := json.Unmarshal(ev.Result, &res) == nil
		text := ""
		if ok && len(res.Content) == 1 {
			text = res.Content[0].Text
		}
		return f.release(ev.ToolUseID, endedAs(text, ok && res.Status == "error"), ev.Result)
	case *runtime.TextMessageStart:
		cp := *ev
		cp.MessageID = f.id(ev.MessageID)
		return append(f.releaseAll(), &cp)
	case *runtime.TextMessageContent:
		cp := *ev
		cp.MessageID = f.id(ev.MessageID)
		return []runtime.Event{&cp}
	case *runtime.TextMessageEnd:
		cp := *ev
		cp.MessageID = f.id(ev.MessageID)
		return []runtime.Event{&cp}
	case *runtime.RunFinished:
		return append(f.releaseAll(), f.finished(ev))
	case *runtime.RunError:
		return append(f.releaseAll(), visitorError(ev.Code))
	}
	return nil
}

func (f *widgetFilter) id(raw string) string { return visitorID(f.widget, raw) }

// SECURITY: an outcome is an approval; it is rebuilt for a visitor who may decide it and refused to any other.
func (f *widgetFilter) finished(ev *runtime.RunFinished) runtime.Event {
	cp := *ev
	cp.Result = nil
	if len(cp.Outcome) == 0 {
		return &cp
	}
	var outcome struct {
		Type       string          `json:"type"`
		Interrupts []run.Interrupt `json:"interrupts"`
	}
	if !f.decides || json.Unmarshal(cp.Outcome, &outcome) != nil {
		return visitorError("awaiting_approval")
	}
	outcome.Interrupts = visitorInterrupts(f.widget, outcome.Interrupts)
	cp.Outcome, _ = json.Marshal(outcome)
	return &cp
}

func (f *widgetFilter) release(callID, state string, result json.RawMessage) []runtime.Event {
	i := slices.IndexFunc(f.held, func(r *runtime.ToolCallResult) bool { return r.ToolCallID == callID })
	if i < 0 {
		return nil
	}
	cp := *f.held[i]
	f.held = slices.Delete(f.held, i, i+1)
	cp.ToolCallID, cp.MessageID = f.id(callID), f.id(cp.MessageID)
	cp.Content = toolView(f.known[f.names[callID]], state).content()
	out := []runtime.Event{&cp}
	if content, ok := cardContent(f.templates, f.names[callID], state, cp.ToolCallID, result); ok {
		out = append(out, &activitySnapshot{
			Type: eventActivity, MessageID: "card_" + cp.ToolCallID, ActivityType: cardActivity, Replace: true, Content: content,
		})
	}
	return out
}

// NOTE: a result with no checkpoint is a stored one played again; it reads as done.
func (f *widgetFilter) releaseAll() []runtime.Event {
	var out []runtime.Event
	for len(f.held) > 0 {
		out = append(out, f.release(f.held[0].ToolCallID, toolDone, nil)...)
	}
	return out
}

// SECURITY: only the codes the widget acts on pass; every other failure reads the same.
func visitorError(code string) *runtime.RunError {
	out := &runtime.RunError{Type: runtime.EventRunError, Message: textRunFailed}
	switch code {
	case "cancelled", "interrupted", "awaiting_approval", detachedCode:
		out.Code = code
	}
	return out
}
