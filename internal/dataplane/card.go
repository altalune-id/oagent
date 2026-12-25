package dataplane

import (
	"context"
	"encoding/json"

	"altalune.id/oagent/internal/kernel/runtime"
	"altalune.id/oagent/internal/kernel/toolcard"
	"altalune.id/oagent/internal/run"
)

const (
	eventActivity runtime.EventType = "ACTIVITY_SNAPSHOT"
	cardActivity  string            = "a2ui-surface"
)

// NOTE: ours alone to send; the runtime's decoder does not know it, so a runtime cannot forge a card.
type activitySnapshot struct {
	Type         runtime.EventType `json:"type"`
	MessageID    string            `json:"messageId"`
	ActivityType string            `json:"activityType"`
	Replace      bool              `json:"replace"`
	Content      json.RawMessage   `json:"content"`
}

// EventType implements runtime.Event.
func (a *activitySnapshot) EventType() runtime.EventType { return a.Type }

// SECURITY: only a signed-in visitor sees cards of tools that are not open to visitors.
func restricted(t run.ThreadScope) bool { return t.Visitor != run.VisitorSigned }

// NOTE: templates come from the run's own agent version; a failed load only costs the cards.
func (h *Handler) cardsOf(ctx context.Context, r *run.Run, visitorsOnly bool) map[string]toolcard.Template {
	if h.d.Details == nil {
		return nil
	}
	cards, err := h.d.Details.ToolCards(ctx, r.AgentVersionID, visitorsOnly)
	if err != nil {
		h.d.Log.WarnContext(ctx, "dataplane: tool cards", "run", r.PublicID, "err", err.Error())
	}
	return cards
}

// SECURITY: the one place a tool result reaches a visitor, and only through its template; only a call that ended well has a card.
func cardContent(cards map[string]toolcard.Template, name, state, callID string, result json.RawMessage) (json.RawMessage, bool) {
	t, ok := cards[name]
	if !ok || state != toolDone {
		return nil, false
	}
	card, ok := toolcard.Bind(t, result)
	if !ok {
		return nil, false
	}
	return card.Content(callID, "card_"+callID), true
}
