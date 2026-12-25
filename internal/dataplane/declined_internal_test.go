package dataplane

import (
	"context"
	"encoding/json"
	"testing"

	"github.com/google/uuid"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"altalune.id/oagent/internal/kernel/runtime"
	"altalune.id/oagent/internal/run"
)

func TestWidgetFilter_ADeclinedCallSaysSo(t *testing.T) {
	for _, tc := range []struct{ name, text, want string }{
		{"declined by the visitor", "DENIED: rejected", toolDeclined},
		{"denied for another reason", "DENIED: This approval expired", toolFailed},
	} {
		t.Run(tc.name, func(t *testing.T) {
			f := &widgetFilter{names: map[string]string{}}
			f.Filter(&runtime.ToolCallStart{ToolCallID: "c1", ToolCallName: "pay"})
			f.Filter(&runtime.ToolCallResult{ToolCallID: "c1", MessageID: "m1"})
			result, err := json.Marshal(map[string]any{"status": "error", "content": []map[string]string{{"text": tc.text}}})
			require.NoError(t, err)
			out := f.Filter(&runtime.Checkpoint{ToolUseID: "c1", Result: result})
			require.Len(t, out, 1)
			assert.Equal(t, toolState{State: tc.want}.content(), out[0].(*runtime.ToolCallResult).Content)

			body, err := json.Marshal(map[string]any{"id": "m1", "role": "tool", "toolCallId": "c1", "content": tc.text, "error": tc.text})
			require.NoError(t, err)
			got := (&Handler{}).visitorBodies(context.Background(), uuid.Nil, []run.Message{{Role: run.RoleTool, Body: body}})
			want, err := json.Marshal(string(toolState{State: tc.want}.content()))
			require.NoError(t, err)
			var view visitorMessage
			require.NoError(t, json.Unmarshal(got[0], &view))
			assert.JSONEq(t, string(toolState{State: tc.want}.content()), string(view.Content), string(want))
		})
	}
}
