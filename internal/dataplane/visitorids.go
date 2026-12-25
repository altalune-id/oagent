package dataplane

import (
	"crypto/hmac"
	"crypto/sha256"
	"encoding/hex"
	"slices"

	"github.com/google/uuid"

	"altalune.id/oagent/internal/run"
)

// SECURITY: a model provider builds a call id from the tool's name, so a visitor is sent a keyed digest of every such id.
func visitorID(widgetID uuid.UUID, id string) string {
	if id == "" {
		return ""
	}
	mac := hmac.New(sha256.New, widgetID[:])
	mac.Write([]byte(id))
	return "v_" + hex.EncodeToString(mac.Sum(nil)[:16])
}

func visitorIDs(widgetID uuid.UUID, ids []string) []string {
	out := make([]string, len(ids))
	for i, id := range ids {
		out[i] = visitorID(widgetID, id)
	}
	return out
}

func visitorInterrupts(widgetID uuid.UUID, in []run.Interrupt) []run.Interrupt {
	out := slices.Clone(in)
	for i := range out {
		out[i].ID, out[i].ToolCallID = visitorID(widgetID, out[i].ID), visitorID(widgetID, out[i].ToolCallID)
	}
	return out
}
