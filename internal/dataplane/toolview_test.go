package dataplane_test

import (
	"bytes"
	"encoding/json"
	"maps"
	"net/http"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"testing"

	"github.com/google/uuid"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"altalune.id/oagent/internal/dataplane"
	"altalune.id/oagent/internal/run"
	"altalune.id/oagent/internal/testutil/fakes"
)

const (
	marker     = "TOOLMARKER"
	markedTool = "record_" + marker
)

// NOTE: markedStream is the tool call turn with a marker planted in the arguments, the result and the checkpoint.
func markedStream(t *testing.T, status string) []byte {
	t.Helper()
	lines := strings.Split(string(runtimeStream(t, "tool_call")), "\n")
	for i, l := range lines {
		if strings.Contains(l, `"TOOL_CALL_`) || strings.Contains(l, `"OAGENT_CHECKPOINT"`) {
			l = strings.ReplaceAll(strings.ReplaceAll(l, "cash", marker), "record_expense", markedTool)
			lines[i] = strings.Replace(l, `"status":"success"`, `"status":"`+status+`"`, 1)
		}
	}
	return []byte(strings.Join(lines, "\n"))
}

func (wp *widgetPlane) grantTool(labelRunning, labelDone string) {
	server := uuid.New()
	wp.servers.Servers = map[uuid.UUID]run.OpenedServer{server: {Name: "yasaku", URL: "https://mcp.example.com"}}
	v := wp.agents.Versions[wp.version]
	v.MCPServers = []run.MCPGrant{{ServerID: server, Tools: []run.ToolGrant{
		{Name: markedTool, Visitors: true, LabelRunning: labelRunning, LabelDone: labelDone},
	}}}
}

// NOTE: the runtime echoes the run id it is sent; the recorded stream holds a fixed one.
func (wp *widgetPlane) echoRunID() {
	wp.rt.BeforeTurn = func() {
		next := &wp.rt.Replies[0]
		next.Stream = bytes.ReplaceAll(next.Stream, []byte("Rn5Q8wYk2HhT3mVz7XcLp"), []byte(wp.runIDs()[0]))
	}
}

func assertNoToolDetail(t *testing.T, where string, body []byte) {
	t.Helper()
	for _, secret := range []string{marker, "record_expense", "yasaku", "25000", "TOOL_CALL_ARGS", "OAGENT_"} {
		assert.NotContains(t, string(body), secret, where)
	}
}

// NOTE: the three ways a visitor sees a tool call: the live stream, the replay of an idempotent retry and the history.
func (wp *widgetPlane) toolSurfaces(t *testing.T, status string) map[string][]byte {
	t.Helper()
	s := wp.session(t, `{}`)
	post := func() reply {
		return wp.do(t, http.MethodPost, wp.route("/runs"), body("main", "record lunch"),
			"Authorization", "Bearer "+s.Token, "Idempotency-Key", "one")
	}
	wp.reply(markedStream(t, status))
	wp.echoRunID()
	live := post()
	require.Equal(t, http.StatusOK, live.status, "%s", live.body)
	replayed := post()
	require.Equal(t, http.StatusOK, replayed.status, "%s", replayed.body)
	history := wp.as(t, s, http.MethodGet, "/threads/main/messages", "")
	require.Equal(t, http.StatusOK, history.status)
	runView := wp.as(t, s, http.MethodGet, "/runs/"+wp.runIDs()[0], "")
	require.Equal(t, http.StatusOK, runView.status)
	return map[string][]byte{"live": live.body, "replay": replayed.body, "history": history.body, "run": runView.body}
}

func TestWidgetTools_ShowOnlyStateAndLabel(t *testing.T) {
	wp := newWidgetPlane(t, nil)
	wp.grantTool("Saving your expense", "Expense saved")

	got := wp.toolSurfaces(t, "success")

	for where, b := range got {
		assertNoToolDetail(t, where, b)
	}
	done := `{\"state\":\"done\",\"label\":\"Expense saved\"}`
	for _, where := range []string{"live", "replay", "history"} {
		assert.Contains(t, string(got[where]), "Saving your expense", where)
		assert.Contains(t, string(got[where]), done, where)
	}
	assert.Contains(t, string(got["live"]), "RUN_FINISHED")
	var view map[string]any
	require.NoError(t, json.Unmarshal(got["run"], &view))
	for _, k := range []string{"usage", "cost_micros", "error_code", "attempt"} {
		assert.NotContains(t, view, k)
	}
}

func TestWidgetTools_WithoutALabelTheServerSendsNoText(t *testing.T) {
	for status, state := range map[string]string{"success": "done", "error": "failed"} {
		t.Run(status, func(t *testing.T) {
			wp := newWidgetPlane(t, nil)
			wp.grantTool("", "")

			got := wp.toolSurfaces(t, status)

			want := `{\"state\":\"` + state + `\",\"label\":\"\"}`
			for _, where := range []string{"live", "replay", "history"} {
				assertNoToolDetail(t, where, got[where])
				assert.Contains(t, string(got[where]), want, where)
				for _, text := range []string{"Working on it", `Done`, "That didn"} {
					assert.NotContains(t, string(got[where]), text, where)
				}
			}
			assert.Contains(t, string(got["live"]), `"toolCallName":""`)
			assert.Contains(t, string(got["history"]), `"name":""`)
		})
	}
}

func TestWidgetTools_AFailedCallNeverCarriesTheDoneLabel(t *testing.T) {
	wp := newWidgetPlane(t, nil)
	wp.grantTool("Saving your expense", "Expense saved")

	got := wp.toolSurfaces(t, "error")

	for _, where := range []string{"live", "replay", "history"} {
		assert.Contains(t, string(got[where]), `{\"state\":\"failed\",\"label\":\"\"}`, where)
		assert.NotContains(t, string(got[where]), "Expense saved", where)
	}
}

func TestWidgetTools_TheAPIStillGetsTheWholeCall(t *testing.T) {
	wp := newWidgetPlane(t, nil)
	wp.grantTool("Saving", "Saved")
	wp.reply(markedStream(t, "success"))

	resp := wp.post(t, projectKey, "AGENTpub", body("main", "record lunch"), "Oagent-User", "alice")

	require.Equal(t, http.StatusOK, resp.StatusCode)
	assert.Contains(t, resp.Body, marker)
	assert.Contains(t, resp.Body, "yasaku__"+markedTool)
	assert.NotContains(t, resp.Body, "OAGENT_CHECKPOINT")
}

func TestWidgetStream_ARunErrorHoldsNoInternalCode(t *testing.T) {
	wp := newWidgetPlane(t, nil)
	s := wp.session(t, `{}`)
	wp.reply(runtimeStream(t, "model_error"))

	got := wp.do(t, http.MethodPost, wp.route("/runs"), body("main", "hello"), "Authorization", "Bearer "+s.Token)

	require.Equal(t, http.StatusOK, got.status)
	assert.Contains(t, string(got.body), `"type":"RUN_ERROR","message":"The run failed."}`)
	assert.NotRegexp(t, `RUN0|AGT0|"code"`, string(got.body))
}

func TestWidgetRuns_TakeAWholeHistoryUpToOneMiB(t *testing.T) {
	wp := newWidgetPlane(t, nil)
	s := wp.signed(t, "alice")
	history := func(size int, last string) string {
		return `{"threadId":"main","messages":[{"id":"old","role":"assistant","content":"` + strings.Repeat("a", size) +
			`"},{"id":"m","role":"user","content":"` + last + `"}]}`
	}
	wp.reply(runtimeStream(t, "plain_reply"))
	assert.Equal(t, http.StatusOK, wp.as(t, s, http.MethodPost, "/runs", history(900<<10, "hello")).status)
	assert.Equal(t, http.StatusRequestEntityTooLarge, wp.as(t, s, http.MethodPost, "/runs", history(1<<20, "hello")).status)
	assert.Equal(t, http.StatusBadRequest, wp.as(t, s, http.MethodPost, "/runs", history(1, strings.Repeat("a", 33<<10))).status)
	api := wp.post(t, projectKey, "AGENTpub", history(100<<10, "hello"), "Oagent-User", "alice")
	assert.Equal(t, http.StatusRequestEntityTooLarge, api.StatusCode, "the API keeps its 64 KiB")
}

func keysOf(t *testing.T, raw []byte) []string {
	t.Helper()
	var m map[string]json.RawMessage
	require.NoError(t, json.Unmarshal(raw, &m), "%s", raw)
	return slices.Sorted(maps.Keys(m))
}

func TestWidgetRunView_HoldsExactlyItsOwnFields(t *testing.T) {
	wp := newWidgetPlane(t, nil)
	s := wp.session(t, `{}`)
	require.Equal(t, http.StatusOK, wp.say(t, s, "main", "hello").status)
	id := wp.runIDs()[0]
	want := []string{"ended_at", "id", "started_at", "status", "thread_id"}

	assert.Equal(t, want, keysOf(t, wp.as(t, s, http.MethodGet, "/runs/"+id, "").body))
	assert.Equal(t, want, keysOf(t, wp.as(t, s, http.MethodPost, "/runs/"+id+"/cancel", "").body))
}

// NOTE: parkedOnApproval plants the marker in the gated tool's name and arguments; the preview names both.
func parkedOnApproval(t *testing.T, visitor func(wp *widgetPlane) sessionReply) (*widgetPlane, *approvals, sessionReply, reply) {
	t.Helper()
	ap := &approvals{ra: &fakes.RunApprovals{}}
	wp := newWidgetPlane(t, nil, func(d *dataplane.Deps) { d.Approvals = ap })
	ap.store = wp.store
	wp.svc.WithApprovals(ap.ra)
	s := visitor(wp)
	stream := strings.ReplaceAll(string(approvalStream(t)), "record_expense", markedTool)
	wp.reply([]byte(strings.ReplaceAll(stream, "cash", marker)))
	wp.echoRunID()
	got := wp.as(t, s, http.MethodPost, "/runs", body(clientThread, "spend it"))
	require.Equal(t, http.StatusOK, got.status, "%s", got.body)
	return wp, ap, s, got
}

// NOTE: dropPreview removes the interrupt message, the one field that may name the tool.
func dropPreview(b []byte) string {
	return regexp.MustCompile(`"message":"the preview of [^"]*",`).ReplaceAllString(string(b), "")
}

func signedAlice(t *testing.T) func(wp *widgetPlane) sessionReply {
	return func(wp *widgetPlane) sessionReply { return wp.signed(t, "alice") }
}

func TestWidgetApproval_OnlyThePreviewNamesTheTool(t *testing.T) {
	wp, _, s, live := parkedOnApproval(t, signedAlice(t))
	id := wp.runIDs()[0]
	preview := "the preview of " + markedTool
	history := wp.as(t, s, http.MethodGet, "/threads/"+clientThread+"/messages", "")
	view := wp.as(t, s, http.MethodGet, "/runs/"+id, "")

	for where, b := range map[string][]byte{"stream": live.body, "run": view.body} {
		assert.Contains(t, string(b), preview, where)
		assert.NotContains(t, dropPreview(b), marker, where)
	}
	assert.NotContains(t, string(history.body), marker)

	other := wp.signed(t, "bob")
	assert.Equal(t, http.StatusNotFound, wp.as(t, other, http.MethodGet, "/runs/"+id, "").status)
	assert.NotContains(t, string(wp.as(t, other, http.MethodGet, "/threads/"+clientThread+"/messages", "").body), marker)

	open := wp.openInterrupts(t, s)
	wp.rt.BeforeTurn = nil
	wp.reply(runtimeStream(t, "plain_reply"))
	decided := wp.as(t, s, http.MethodPost, "/runs",
		resumeBody(`[{"interruptId":"`+open[0]+`","status":"resolved","payload":{"approved":true}}]`))
	require.Equal(t, http.StatusOK, decided.status, "%s", decided.body)
	for where, got := range map[string]reply{
		"resumed": decided,
		"history": wp.as(t, s, http.MethodGet, "/threads/"+clientThread+"/messages", ""),
		"run":     wp.as(t, s, http.MethodGet, "/runs/"+id, ""),
	} {
		assert.NotContains(t, string(got.body), marker, where)
	}
}

func TestWidgetApproval_AnAnonymousVisitorIsNeverShownOne(t *testing.T) {
	wp, _, s, live := parkedOnApproval(t, func(wp *widgetPlane) sessionReply { return wp.session(t, `{}`) })
	id := wp.runIDs()[0]

	for where, b := range map[string][]byte{
		"stream": live.body, "run": wp.as(t, s, http.MethodGet, "/runs/"+id, "").body,
		"history": wp.as(t, s, http.MethodGet, "/threads/"+clientThread+"/messages", "").body,
	} {
		assert.NotContains(t, string(b), marker, where)
		assert.NotContains(t, string(b), "interrupt\"", where)
		assert.NotContains(t, string(b), "interrupts", where)
	}
	assert.Contains(t, string(live.body), "awaiting_approval")
}

func TestWidgetTools_APageThatSplitsACallKeepsTheState(t *testing.T) {
	for status, want := range map[string]struct{ state, label string }{"success": {"done", "Expense saved"}, "error": {"failed", ""}} {
		t.Run(status, func(t *testing.T) {
			wp := newWidgetPlane(t, nil)
			wp.grantTool("Saving your expense", "Expense saved")
			s := wp.session(t, `{}`)
			wp.reply(markedStream(t, status))
			wp.echoRunID()
			require.Equal(t, http.StatusOK, wp.as(t, s, http.MethodPost, "/runs", body("main", "record lunch")).status)
			var page struct {
				Messages []struct {
					Seq     int64 `json:"seq"`
					Message struct {
						Role string `json:"role"`
					} `json:"message"`
				} `json:"messages"`
			}
			require.NoError(t, json.Unmarshal(wp.as(t, s, http.MethodGet, "/threads/main/messages", "").body, &page))
			i := slices.IndexFunc(page.Messages, func(m struct {
				Seq     int64 `json:"seq"`
				Message struct {
					Role string `json:"role"`
				} `json:"message"`
			}) bool {
				return m.Message.Role == "tool"
			})
			require.Positive(t, i)

			got := wp.as(t, s, http.MethodGet, "/threads/main/messages?after="+strconv.FormatInt(page.Messages[i-1].Seq, 10), "")

			assertNoToolDetail(t, "page", got.body)
			assert.Contains(t, string(got.body), `{\"state\":\"`+want.state+`\",\"label\":\"`+want.label+`\"}`)
		})
	}
}
