package run

import (
	"context"
	"encoding/json"
	"time"

	"github.com/google/uuid"
)

// NOTE: approvalResponseSchema is the AG-UI responseSchema of an approval interrupt: what a resume[] payload may hold.
const approvalResponseSchema = `{"type":"object","properties":{"approved":{"type":"boolean"},"text":{"type":"string"}},` +
	`"required":["approved"]}`

// Interrupt is one open AG-UI interrupt of a run that waits on an approval.
type Interrupt struct {
	ID             string            `json:"id"`
	Reason         string            `json:"reason"`
	ToolCallID     string            `json:"toolCallId"`
	Message        string            `json:"message"`
	ExpiresAt      string            `json:"expiresAt"`
	ResponseSchema json.RawMessage   `json:"responseSchema"`
	Metadata       map[string]string `json:"metadata"`
}

// SECURITY: the outcome names each call by its tool call id; the runtime's Strands interrupt id never leaves Go.
func (s *Service) interruptOutcome(ctx context.Context, t *turn) json.RawMessage {
	calls, err := s.Interrupts(ctx, t.run.ID)
	if err != nil || calls == nil {
		s.log.WarnContext(ctx, "run: no approval for the interrupt outcome", "run", t.run.PublicID)
		return nil
	}
	raw, _ := json.Marshal(struct {
		Type       string      `json:"type"`
		Interrupts []Interrupt `json:"interrupts"`
	}{Type: "interrupt", Interrupts: calls})
	return raw
}

// Interrupts returns a run's approval as the AG-UI interrupts its stream ended with, nil when it has none.
func (s *Service) Interrupts(ctx context.Context, runID uuid.UUID) ([]Interrupt, error) {
	if s.approvals == nil {
		return nil, nil
	}
	a, err := s.approvals.Latest(ctx, runID)
	// SECURITY: a decided or expired approval is over; its preview is not shown again.
	if err != nil || a == nil || a.Status != approvalPending {
		return nil, err
	}
	out := make([]Interrupt, 0, len(a.Calls))
	for _, c := range a.Calls {
		out = append(out, Interrupt{
			ID: c.ToolCallID, Reason: "tool_call", ToolCallID: c.ToolCallID, Message: a.Preview,
			ExpiresAt: a.ExpiresAt.UTC().Format(time.RFC3339), ResponseSchema: json.RawMessage(approvalResponseSchema),
			Metadata: map[string]string{"approval": a.PublicID},
		})
	}
	return out, nil
}
