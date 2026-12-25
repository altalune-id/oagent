//go:build integration

package run_test

import (
	"testing"

	"github.com/google/uuid"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"altalune.id/oagent/internal/run"
)

func TestStore_OpenAIThreadStartsWithItsHistoryConsumed(t *testing.T) {
	f := newPgFixture(t)
	s := f.seed(t)
	ctx := in(s.org)
	user := f.endUser(t, s)
	oneShot := run.ThreadScope{Kind: run.ThreadKindOpenAI}
	th, err := f.store.UpsertThread(ctx, oneShot, s.project, s.agent, uuid.NewString(), user)
	require.NoError(t, err)
	assert.Equal(t, run.ThreadKindOpenAI, th.Kind)
	answer := run.Message{Role: run.RoleAssistant, Body: userMsg("earlier answer", "").Body}

	claim, seq, err := f.store.ClaimAndAppend(ctx, th.ID, uuid.NewString(), ttl, userMsg("question", ""), nil,
		userMsg("earlier question", ""), answer)

	require.NoError(t, err)
	require.Equal(t, run.Claimed, claim)
	history, err := f.store.History(ctx, th.ID, uuid.Nil, 40)
	require.NoError(t, err)
	require.Len(t, history, 2)
	assert.Equal(t, run.RoleUser, history[0].Role)
	assert.Equal(t, run.RoleAssistant, history[1].Role)
	all, err := f.store.ThreadMessages(ctx, th.ID, 0, 10)
	require.NoError(t, err)
	require.Len(t, all, 3)
	assert.Equal(t, seq, all[2].Seq)
	assert.Equal(t, run.MessagePending, all[2].Status)
}
