package dataplane

import (
	"context"
	"encoding/json"

	"github.com/google/uuid"

	"altalune.id/oagent/internal/run"
)

type visitorMessage struct {
	ID         string            `json:"id"`
	Role       string            `json:"role"`
	Content    json.RawMessage   `json:"content,omitempty"`
	ToolCalls  []visitorToolCall `json:"toolCalls,omitempty"`
	ToolCallID string            `json:"toolCallId,omitempty"`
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
func (h *Handler) visitorBodies(ctx context.Context, widgetID uuid.UUID, msgs []run.Message) []json.RawMessage {
	labels, versions := map[uuid.UUID]map[string]run.ToolLabel{}, map[uuid.UUID]map[string]run.ToolLabel{}
	labelsFor := func(m run.Message) map[string]run.ToolLabel {
		if m.RunID == nil {
			return nil
		}
		known, ok := labels[*m.RunID]
		if !ok {
			if r, err := h.d.Store.RunByID(ctx, *m.RunID); err == nil {
				var loaded bool
				if known, loaded = versions[r.AgentVersionID]; !loaded {
					known = h.labelsOf(ctx, r)
					versions[r.AgentVersionID] = known
				}
			}
			labels[*m.RunID] = known
		}
		return known
	}
	names := map[string]string{}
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
				call.Function.Name = toolView(labelsFor(m)[c.Function.Name], toolRunning).Label
				view.ToolCalls = append(view.ToolCalls, call)
			}
		case "tool":
			text, _ := textOf(in.Content)
			state := endedAs(text, len(in.Error) > 0)
			view.ToolCallID = visitorID(widgetID, in.ToolCallID)
			view.Content = toolView(labelsFor(m)[names[in.ToolCallID]], state).content()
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
