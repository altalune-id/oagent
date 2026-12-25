package dataplane_test

import (
	"context"
	"net/http"
	"strings"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"altalune.id/oagent/internal/dataplane"
	"altalune.id/oagent/internal/run"
	"altalune.id/oagent/internal/testutil/fakes"
	"altalune.id/oagent/internal/widget"
)

const freeTool = "yasaku__search_web"

func toolLines(id, name string, extra ...string) []string {
	return append([]string{
		`{"type":"TOOL_CALL_START","toolCallId":"` + id + `","toolCallName":"` + name + `","parentMessageId":"msg_asst_1"}`,
		`{"type":"TOOL_CALL_ARGS","toolCallId":"` + id + `","delta":"{}"}`,
		`{"type":"TOOL_CALL_END","toolCallId":"` + id + `"}`,
	}, extra...)
}

func resultLine(id string) string {
	return `{"type":"TOOL_CALL_RESULT","messageId":"msg_tool_` + id + `","toolCallId":"` + id + `","content":"x","role":"tool"}`
}

func checkpointLine(id, name, status string) string {
	return `{"type":"OAGENT_CHECKPOINT","toolUseId":"` + id + `","name":"` + name + `","input":{},"result":{"status":"` + status + `","content":[{"text":"x"}]}}`
}

// NOTE: a failed free call checkpoints before a gated call parks the run; the resume plays it again with no checkpoint.
func failedFreeThenGated(t *testing.T) (parkedStream, resumedStream []byte) {
	t.Helper()
	gate := strings.Split(string(approvalStream(t)), "\n")
	parked := append([]string{gate[0]}, toolLines("call_free", freeTool, resultLine("call_free"), checkpointLine("call_free", freeTool, "error"))...)
	parked = append(parked, gate[1:]...)
	done := strings.Split(string(runtimeStream(t, "tool_call")), "\n")
	resumed := append([]string{done[0]}, toolLines("call_free", freeTool, resultLine("call_free"))...)
	resumed = append(resumed, done[1:]...)
	return []byte(strings.Join(parked, "\n")), []byte(strings.Join(resumed, "\n"))
}

func TestWidgetTools_AFailedCallPlayedAgainStaysFailed(t *testing.T) {
	ap := &approvals{ra: &fakes.RunApprovals{}}
	wp := newWidgetPlane(t, nil, func(d *dataplane.Deps) { d.Approvals = ap })
	ap.store = wp.store
	wp.svc.WithApprovals(ap.ra)
	wp.grantTool("Saving", "Saved")
	s := wp.signed(t, "alice")
	parked, resumed := failedFreeThenGated(t)
	wp.reply(parked)
	wp.echoRunID()
	first := func() reply {
		return wp.do(t, http.MethodPost, wp.route("/runs"), body(clientThread, "spend it"),
			"Authorization", "Bearer "+s.Token, "Idempotency-Key", "one")
	}
	require.Equal(t, http.StatusOK, first().status)
	open := wp.openInterrupts(t, s)
	wp.reply(resumed)

	live := wp.as(t, s, http.MethodPost, "/runs",
		resumeBody(`[{"interruptId":"`+open[0]+`","status":"resolved","payload":{"approved":true}}]`))

	require.Equal(t, http.StatusOK, live.status, "%s", live.body)
	replayed := first()
	require.Equal(t, http.StatusOK, replayed.status, "%s", replayed.body)
	history := wp.as(t, s, http.MethodGet, "/threads/"+clientThread+"/messages", "")
	failed := `{\"state\":\"failed\",\"label\":\"\"}`
	for where, b := range map[string][]byte{"live": live.body, "replay": replayed.body, "history": history.body} {
		assert.Equal(t, 1, strings.Count(string(b), failed), "%s: %s", where, b)
	}
	at := strings.Index(string(live.body), failed)
	assert.Less(t, at, strings.Index(string(live.body), `"TEXT_MESSAGE_START"`), "sent at once, not held for the text")
	lines := strings.Split(string(live.body), "\n")
	for i, l := range lines {
		if strings.Contains(l, failed) {
			assert.NotContains(t, strings.Join(lines[:i], "\n"), `\"state\":\"done\"`, "released before the gated call ran")
		}
	}
}

func TestWidgetHistory_ReadsNoCredentialAndEachVersionOnce(t *testing.T) {
	wp := newWidgetPlane(t, nil)
	wp.grantTool("Saving your expense", "Expense saved")
	s := wp.session(t, `{}`)
	for _, thread := range []string{"one", "two"} {
		wp.reply(markedStream(t, "success"))
		require.Equal(t, http.StatusOK, wp.as(t, s, http.MethodPost, "/runs", body("main", thread)).status)
	}
	opened, named := len(wp.servers.Opened), len(wp.servers.Named)
	wp.servers.OpenErr = assert.AnError

	got := wp.as(t, s, http.MethodGet, "/threads/main/messages", "")

	assert.Equal(t, 2, strings.Count(string(got.body), "Saving your expense"), "%s", got.body)
	assert.Len(t, wp.servers.Opened, opened)
	assert.Len(t, wp.servers.Named, named+1)
}

type deadlineCanceller struct {
	next dataplane.Canceller
	left []time.Duration
}

func (c *deadlineCanceller) Cancel(ctx context.Context, id uuid.UUID) error {
	if at, ok := ctx.Deadline(); ok {
		c.left = append(c.left, time.Until(at))
	} else {
		c.left = append(c.left, -1)
	}
	return c.next.Cancel(ctx, id)
}

func TestWidgetLogout_IsBoundedOnceItLeavesTheRequest(t *testing.T) {
	spy := &deadlineCanceller{}
	wp := newWidgetPlane(t, nil, func(d *dataplane.Deps) { spy.next, d.Canceller = d.Canceller, spy })
	s := wp.session(t, `{}`)
	require.Equal(t, http.StatusOK, wp.say(t, s, "main", "hello").status)
	wp.park(t)

	require.Equal(t, http.StatusNoContent, wp.logout(t, s.Visitor, "").status)

	require.Len(t, spy.left, 1)
	assert.Positive(t, spy.left[0])
	assert.LessOrEqual(t, spy.left[0], widget.LogoutTimeout)
}

type lateRuns struct {
	run.Store
	calls int
}

func (l *lateRuns) VisitorRuns(ctx context.Context, id uuid.UUID, v run.VisitorIdentity) (bool, []uuid.UUID, error) {
	l.calls++
	known, open, err := l.Store.VisitorRuns(ctx, id, v)
	switch l.calls {
	case 1:
		return false, nil, err
	case 2:
		return known, nil, err
	}
	return known, open, err
}

func TestWidgetLogout_ListsAgainAfterALateRevoke(t *testing.T) {
	wp := newWidgetPlane(t, nil, func(d *dataplane.Deps) { d.Store = &lateRuns{Store: d.Store} })
	s := wp.session(t, `{}`)
	require.Equal(t, http.StatusOK, wp.say(t, s, "main", "hello").status)
	open := wp.park(t)

	require.Equal(t, http.StatusNoContent, wp.logout(t, s.Visitor, "").status)

	assert.Equal(t, run.StatusCancelled, wp.status(t, open), "a run that shows up only after the revoke is cancelled")
}
