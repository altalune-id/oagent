package dataplane_test

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"strings"
	"testing"

	"github.com/google/uuid"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"altalune.id/oagent/internal/dataplane"
	"altalune.id/oagent/internal/run"
	"altalune.id/oagent/internal/testutil/fakes"
	"altalune.id/oagent/internal/widget"
)

// NOTE: providers build a call id from the tool's name, so the marker is planted in the id.
const providerID = "functions.yasaku__record_" + marker + ":0"

func withProviderID(stream []byte, recorded string) []byte {
	return []byte(strings.ReplaceAll(string(stream), recorded, providerID))
}

func recordedCallID(t *testing.T, stream []byte) string {
	t.Helper()
	_, after, ok := strings.Cut(string(stream), `"toolCallId":"`)
	require.True(t, ok)
	id, _, _ := strings.Cut(after, `"`)
	return id
}

func valuesOf(t *testing.T, body []byte, key string) []string {
	t.Helper()
	var out []string
	var walk func(v any)
	walk = func(v any) {
		switch x := v.(type) {
		case map[string]any:
			for k, val := range x {
				if s, ok := val.(string); ok && k == key {
					out = append(out, s)
				}
				walk(val)
			}
		case []any:
			for _, val := range x {
				walk(val)
			}
		}
	}
	for line := range strings.Lines(string(body)) {
		raw := strings.TrimSpace(strings.TrimPrefix(line, "data: "))
		var v any
		if json.Unmarshal([]byte(raw), &v) == nil {
			walk(v)
		}
	}
	return out
}

func TestWidgetIDs_AProviderCallIDNeverReachesAVisitor(t *testing.T) {
	wp := newWidgetPlane(t, nil)
	wp.grantTool("Saving", "Saved")
	stream := markedStream(t, "success")
	stream = withProviderID(stream, recordedCallID(t, stream))
	s := wp.session(t, `{}`)
	post := func() reply {
		return wp.do(t, http.MethodPost, wp.route("/runs"), body("main", "x"), "Authorization", "Bearer "+s.Token, "Idempotency-Key", "one")
	}
	wp.reply(stream)
	wp.echoRunID()
	live, replayed := post(), post()
	history := wp.as(t, s, http.MethodGet, "/threads/main/messages", "")

	for where, b := range map[string][]byte{"live": live.body, "replay": replayed.body, "history": history.body} {
		assert.NotContains(t, string(b), marker, where)
	}
	ids := valuesOf(t, live.body, "toolCallId")
	require.NotEmpty(t, ids)
	alias := ids[0]
	assert.NotEmpty(t, alias)
	for _, id := range append(ids, valuesOf(t, replayed.body, "toolCallId")...) {
		assert.Equal(t, alias, id)
	}
	assert.Equal(t, []string{alias}, valuesOf(t, history.body, "toolCallId"))
	assert.Contains(t, valuesOf(t, history.body, "id"), alias, "the assistant's call names the same id")
}

func TestWidgetIDs_AnotherWidgetGetsAnotherAlias(t *testing.T) {
	aliases := map[string]bool{}
	for range 2 {
		wp := newWidgetPlane(t, nil)
		stream := markedStream(t, "success")
		s := wp.session(t, `{}`)
		wp.reply(withProviderID(stream, recordedCallID(t, stream)))
		wp.echoRunID()
		live := wp.as(t, s, http.MethodPost, "/runs", body("main", "x"))
		ids := valuesOf(t, live.body, "toolCallId")
		require.NotEmpty(t, ids)
		aliases[ids[0]] = true
	}
	assert.Len(t, aliases, 2)
}

func TestWidgetIDs_ASignedVisitorApprovesByTheIDTheyWereSent(t *testing.T) {
	ap := &approvals{ra: &fakes.RunApprovals{}}
	wp := newWidgetPlane(t, nil, func(d *dataplane.Deps) { d.Approvals = ap })
	ap.store = wp.store
	wp.svc.WithApprovals(ap.ra)
	s := wp.signed(t, "alice")
	stream := strings.ReplaceAll(string(approvalStream(t)), "record_expense", markedTool)
	wp.reply(withProviderID([]byte(stream), "call_1"))
	wp.echoRunID()

	live := wp.as(t, s, http.MethodPost, "/runs", body(clientThread, "spend it"))
	id := wp.runIDs()[0]
	view := wp.as(t, s, http.MethodGet, "/runs/"+id, "")
	history := wp.as(t, s, http.MethodGet, "/threads/"+clientThread+"/messages", "")

	for where, b := range map[string][]byte{"live": live.body, "run": view.body, "history": history.body} {
		assert.NotContains(t, dropPreview(b), marker, where)
	}
	ids := valuesOf(t, view.body, "toolCallId")
	require.Len(t, ids, 1)
	alias := ids[0]
	assert.Contains(t, string(live.body), `"toolCallId":"`+alias+`"`)
	assert.Contains(t, string(live.body), `"id":"`+alias+`"`)
	assert.Contains(t, string(view.body), `"id":"`+alias+`"`)

	resume := func(interrupts string) reply {
		return wp.as(t, s, http.MethodPost, "/runs", resumeBody(interrupts))
	}
	answer := func(interrupt string) string {
		return `[{"interruptId":"` + interrupt + `","status":"resolved","payload":{"approved":true}}]`
	}
	raw := resume(answer(providerID))
	assert.Equal(t, http.StatusBadRequest, raw.status, "%s", raw.body)
	missing := resume(`[]`)
	assert.Contains(t, string(missing.body), alias)
	assert.NotContains(t, string(missing.body), marker)

	wp.rt.BeforeTurn = nil
	wp.reply(runtimeStream(t, "plain_reply"))
	decided := resume(answer(alias))

	require.Equal(t, http.StatusOK, decided.status, "%s", decided.body)
	assert.Equal(t, []bool{true}, ap.decided)
}

func TestWidgetPending_OnlyADeciderIsToldTheApproval(t *testing.T) {
	for name, tc := range map[string]struct {
		visitor func(wp *widgetPlane) sessionReply
		told    bool
	}{
		"anonymous": {visitor: func(wp *widgetPlane) sessionReply { return wp.session(t, `{}`) }},
		"signed":    {visitor: func(wp *widgetPlane) sessionReply { return wp.signed(t, "alice") }, told: true},
	} {
		t.Run(name, func(t *testing.T) {
			wp, _, s, _ := parkedOnApproval(t, tc.visitor)

			got := wp.as(t, s, http.MethodPost, "/runs", body(clientThread, "again"))

			require.Equal(t, http.StatusConflict, got.status, "%s", got.body)
			assert.Contains(t, string(got.body), `"APR001"`)
			assert.Equal(t, tc.told, strings.Contains(string(got.body), "apr_"), "%s", got.body)
		})
	}
}

func TestWidgetMessageID_IsBounded(t *testing.T) {
	wp := newWidgetPlane(t, nil)
	s := wp.session(t, `{}`)
	post := func(n int) reply {
		wp.reply(runtimeStream(t, "plain_reply"))
		return wp.as(t, s, http.MethodPost, "/runs",
			`{"threadId":"main","messages":[{"id":"`+strings.Repeat("a", n)+`","role":"user","content":"hi"}]}`)
	}

	got := post(widget.MaxMessageIDLen + 1)

	require.Equal(t, http.StatusBadRequest, got.status, "%s", got.body)
	assert.Contains(t, string(got.body), "messages.id")
	assert.Empty(t, wp.store.Messages)
	assert.Equal(t, http.StatusOK, post(widget.MaxMessageIDLen).status)
}

type unlistable struct{ run.Store }

func (unlistable) VisitorRuns(context.Context, uuid.UUID, run.VisitorIdentity) (bool, []uuid.UUID, error) {
	return false, nil, errors.New("the lookup failed")
}

func TestWidgetLogout_AProvenVisitorIsRevokedThoughTheLookupFails(t *testing.T) {
	wp := newWidgetPlane(t, nil, func(d *dataplane.Deps) { d.Store = unlistable{d.Store} })
	s := wp.session(t, `{}`)

	got := wp.logout(t, s.Visitor, s.Token)

	assert.Equal(t, http.StatusInternalServerError, got.status, "%s", got.body)
	assert.Equal(t, 1, wp.ws.Revocations())
}
