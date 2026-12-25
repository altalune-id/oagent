package dataplane

import (
	"encoding/json"
	"testing"

	"github.com/stretchr/testify/assert"

	"altalune.id/oagent/internal/kernel/runtime"
	"altalune.id/oagent/internal/run"
)

func TestWidgetFilter_PassesNothingItDoesNotName(t *testing.T) {
	const secret = "TOOLMARKER"
	raw := json.RawMessage(`"` + secret + `"`)
	f := &widgetFilter{names: map[string]string{}, labels: func(string) map[string]run.ToolLabel { return nil }}
	var out []runtime.Event
	for _, e := range []runtime.Event{
		&runtime.RunStarted{Type: runtime.EventRunStarted, RunID: "r"},
		&runtime.ToolCallStart{Type: runtime.EventToolCallStart, ToolCallID: "c", ToolCallName: secret},
		&runtime.ToolCallArgs{Type: runtime.EventToolCallArgs, ToolCallID: "c", Delta: secret},
		&runtime.ToolCallResult{Type: runtime.EventToolCallResult, ToolCallID: "c", Content: raw},
		&runtime.Checkpoint{Type: runtime.EventCheckpoint, ToolUseID: "c", Name: secret, Input: raw, Result: raw},
		&runtime.Terminal{Type: runtime.EventTerminal, Status: secret},
		&runtime.Heartbeat{Type: runtime.EventHeartbeat},
		&runtime.RunFinished{Type: runtime.EventRunFinished, Result: raw},
		&runtime.RunError{Type: runtime.EventRunError, Code: "RUN004", Message: "provider said " + secret},
	} {
		out = append(out, f.Filter(e)...)
	}
	b, err := json.Marshal(out)
	assert.NoError(t, err)
	assert.NotContains(t, string(b), secret)
	assert.NotContains(t, string(b), "RUN004")
}

func TestWidgetFilter_ReleasesEachHeldResultForItsOwnCall(t *testing.T) {
	f := &widgetFilter{names: map[string]string{}, labels: func(string) map[string]run.ToolLabel { return nil }}
	result := func(id string) *runtime.ToolCallResult {
		return &runtime.ToolCallResult{Type: runtime.EventToolCallResult, ToolCallID: id, MessageID: "msg_tool_" + id}
	}
	checkpoint := func(id, status string) *runtime.Checkpoint {
		return &runtime.Checkpoint{Type: runtime.EventCheckpoint, ToolUseID: id, Result: json.RawMessage(`{"status":"` + status + `"}`)}
	}
	sent := func(out []runtime.Event) map[string]string {
		got := map[string]string{}
		for _, e := range out {
			if r, ok := e.(*runtime.ToolCallResult); ok {
				got[r.ToolCallID] = r.MessageID + " " + string(r.Content)
			}
		}
		return got
	}
	id := func(raw string) string { return visitorID(f.widget, raw) }
	assert.Empty(t, f.Filter(result("a")))
	assert.Empty(t, f.Filter(result("b")))

	second := sent(f.Filter(checkpoint("b", "error")))

	assert.Len(t, second, 1)
	assert.Contains(t, second[id("b")], "failed")
	assert.Contains(t, second[id("b")], id("msg_tool_b"), "the result held for that call")
	assert.Contains(t, sent(f.Filter(checkpoint("a", "success")))[id("a")], "done")
	for name, end := range map[string]runtime.Event{
		"text":     &runtime.TextMessageStart{Type: runtime.EventTextMessageStart},
		"finished": &runtime.RunFinished{Type: runtime.EventRunFinished},
		"error":    &runtime.RunError{Type: runtime.EventRunError},
	} {
		f.Filter(result("c"))
		f.Filter(result("d"))
		assert.Len(t, sent(f.Filter(end)), 2, name)
	}
}
