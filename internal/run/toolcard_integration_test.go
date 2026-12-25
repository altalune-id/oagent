//go:build integration

package run_test

import (
	"encoding/json"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"altalune.id/oagent/internal/kernel/toolcard"
	"altalune.id/oagent/internal/run"
	"altalune.id/oagent/internal/testutil/fakes"
)

func TestToolCard_TheStoredResultFillsTheSameCard(t *testing.T) {
	p := newPgRunner(t)
	thread := p.thread(t, p.s)
	p.say(t, p.s, thread)
	p.rt.Replies = []fakes.RuntimeReply{{Stream: stream(t, "tool_call")}}
	exec := run.NewRunner(p.svc, p.store, runnerOpts())
	stop := runFor(t, exec)
	require.True(t, exec.Offer(run.Kick{OrgID: p.s.org, ThreadID: thread}))
	p.waitStatus(t, "completed")
	stop()
	tpl := toolcard.Template{Layout: toolcard.Detail, TitlePath: "/id", Fields: []toolcard.Field{
		{Label: "Amount", Path: "/amount", Kind: toolcard.Money, Currency: "IDR"},
	}}
	live, ok := toolcard.Bind(tpl, json.RawMessage(`{"status":"success","content":[{"json":{"id":"exp_1","amount":25000,"account":"cash"}}]}`))
	require.True(t, ok)

	msgs, err := p.store.ThreadMessages(in(p.s.org), thread, 0, 20)
	require.NoError(t, err)
	var stored []toolcard.Card
	for _, m := range msgs {
		if m.Role != run.RoleTool {
			continue
		}
		var body struct {
			Result json.RawMessage `json:"result"`
		}
		require.NoError(t, json.Unmarshal(m.Body, &body))
		card, ok := toolcard.Bind(tpl, body.Result)
		require.True(t, ok, "%s", m.Body)
		stored = append(stored, card)
	}

	assert.Equal(t, []toolcard.Card{live}, stored)
}
