package dataplane

import (
	"cmp"
	"context"
	"encoding/json"

	"github.com/google/uuid"

	"altalune.id/oagent/internal/kernel/toolcard"
	"altalune.id/oagent/internal/run"
)

type visitorMessage struct {
	ID         string            `json:"id"`
	Role       string            `json:"role"`
	Content    json.RawMessage   `json:"content,omitempty"`
	ToolCalls  []visitorToolCall `json:"toolCalls,omitempty"`
	ToolCallID string            `json:"toolCallId,omitempty"`
	// Card is the content the live stream sent as the activity of this call.
	Card json.RawMessage `json:"card,omitempty"`
}

type visitorToolCall struct {
	ID       string `json:"id"`
	Type     string `json:"type"`
	Function struct {
		Name      string `json:"name"`
		Arguments string `json:"arguments"`
	} `json:"function"`
}

// SECURITY: history is rebuilt field by field from an allow list; a role or field not named here never leaves.
func (h *Handler) visitorBodies(ctx context.Context, scope run.ThreadScope, msgs []run.Message) []json.RawMessage {
	widgetID := scope.WidgetID
	type views struct {
		labels map[string]run.ToolLabel
		cards  map[string]toolcard.Template
	}
	runs, versions := map[uuid.UUID]views{}, map[uuid.UUID]views{}
	viewsFor := func(m run.Message) views {
		if m.RunID == nil {
			return views{}
		}
		known, ok := runs[*m.RunID]
		if !ok {
			if r, err := h.d.Store.RunByID(ctx, *m.RunID); err == nil {
				var loaded bool
				if known, loaded = versions[r.AgentVersionID]; !loaded {
					known = views{labels: h.labelsOf(ctx, r), cards: h.cardsOf(ctx, r, restricted(scope))}
					versions[r.AgentVersionID] = known
				}
			}
			runs[*m.RunID] = known
		}
		return known
	}
	names, earlier := map[string]string{}, h.callsBefore(ctx, msgs)
	out := make([]json.RawMessage, len(msgs))
	for i, m := range msgs {
		var in storedMessage
		view := visitorMessage{}
		if json.Unmarshal(m.AGUIBody(), &in) == nil {
			view.ID, view.Role = in.ID, in.Role
		}
		switch view.Role {
		case "user", "assistant":
			if text, ok := textOf(in.Content); ok && text != "" {
				view.Content, _ = json.Marshal(text)
			}
			for _, c := range in.ToolCalls {
				names[c.ID] = c.Function.Name
				call := visitorToolCall{ID: visitorID(widgetID, c.ID), Type: "function"}
				call.Function.Name = toolView(viewsFor(m).labels[c.Function.Name], toolRunning).Label
				view.ToolCalls = append(view.ToolCalls, call)
			}
		case "tool":
			text, _ := textOf(in.Content)
			state := endedAs(text, len(in.Error) > 0)
			view.ToolCallID = visitorID(widgetID, in.ToolCallID)
			known, name := viewsFor(m), cmp.Or(names[in.ToolCallID], earlier[in.ToolCallID])
			view.Content = toolView(known.labels[name], state).content()
			var stored storedMessage
			if json.Unmarshal(m.Body, &stored) == nil {
				view.Card, _ = cardContent(known.cards, name, state, view.ToolCallID, stored.Result)
			}
		default:
			view = visitorMessage{}
		}
		// SECURITY: a user's id is its own; every other message id may hold a call id.
		if view.Role != "user" {
			view.ID = visitorID(widgetID, view.ID)
		}
		out[i], _ = json.Marshal(view)
	}
	return out
}

// NOTE: a page can start at a result whose call is on the page before; a turn stores each call right before its result.
func (h *Handler) callsBefore(ctx context.Context, msgs []run.Message) map[string]string {
	names := map[string]string{}
	if len(msgs) == 0 || msgs[0].Role != run.RoleTool || msgs[0].ThreadID == uuid.Nil {
		return names
	}
	before, err := h.d.Store.ThreadMessagesBefore(ctx, msgs[0].ThreadID, msgs[0].Seq, 1)
	if err != nil {
		h.d.Log.WarnContext(ctx, "dataplane: the call before a page", "err", err.Error())
		return names
	}
	for _, m := range before {
		var in storedMessage
		if json.Unmarshal(m.AGUIBody(), &in) == nil {
			for _, c := range in.ToolCalls {
				names[c.ID] = c.Function.Name
			}
		}
	}
	return names
}
