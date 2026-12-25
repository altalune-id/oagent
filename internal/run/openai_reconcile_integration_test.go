//go:build integration

package run_test

import (
	"context"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"altalune.id/oagent/internal/run"
	"altalune.id/oagent/internal/testutil/fakes"
)

// NOTE: inlineKicker leases and runs a kicked thread at once, as the runner's lease path does.
type inlineKicker struct {
	t *testing.T
	p *pgRunner
}

func (k inlineKicker) Kick(ctx context.Context, kick run.Kick) error {
	token := uuid.NewString()
	claim, err := k.p.store.Claim(ctx, kick.ThreadID, token, ttl)
	require.NoError(k.t, err)
	if claim != run.Claimed {
		return nil
	}
	_, err = k.p.svc.Execute(ctx, kick.ThreadID, token)
	require.NoError(k.t, err)
	return k.p.store.Release(ctx, kick.ThreadID, token)
}

func (p *pgRunner) oneShot(t *testing.T) uuid.UUID {
	t.Helper()
	th, err := p.store.UpsertThread(in(p.s.org), run.ThreadScope{Kind: run.ThreadKindOpenAI}, p.s.project, p.s.agent,
		uuid.NewString(), p.endUser(t, p.s))
	require.NoError(t, err)
	return th.ID
}

func (p *pgRunner) accept(t *testing.T, thread uuid.UUID, lease time.Duration) string {
	t.Helper()
	token := uuid.NewString()
	claim, _, err := p.store.ClaimAndAppend(in(p.s.org), thread, token, lease, userMsg("hi", ""), nil)
	require.NoError(t, err)
	require.Equal(t, run.Claimed, claim)
	return token
}

func (p *pgRunner) sweepAndReconcile(t *testing.T) {
	t.Helper()
	jobs := run.Jobs(p.store, inlineKicker{t, p}, time.Second)
	for _, name := range []string{"run-sweep", "run-reconcile"} {
		require.NoError(t, job(t, jobs, name).Run(in(p.s.org)))
	}
}

func (p *pgRunner) runsOf(t *testing.T, thread uuid.UUID, status string) int {
	t.Helper()
	return p.count(t, `SELECT count(*) FROM `+p.schema+`.runs WHERE thread_id = $1 AND status LIKE $2`, thread, status)
}

// SECURITY: the client of a request whose run never started was told it failed, so nothing may start it later.
func TestReconcile_AnOpenAIMessageRunsOnlyFromItsRequest(t *testing.T) {
	for name, strand := range map[string]func(t *testing.T, p *pgRunner, thread uuid.UUID){
		"the turn slot refused after the claim": func(t *testing.T, p *pgRunner, thread uuid.UUID) {
			require.NoError(t, p.store.Release(in(p.s.org), thread, p.accept(t, thread, ttl)))
		},
		"the turn failed before writing its run": func(t *testing.T, p *pgRunner, thread uuid.UUID) {
			token := p.accept(t, thread, ttl)
			gone, cancel := context.WithCancel(in(p.s.org))
			cancel()
			_, err := p.svc.ExecuteObserved(gone, thread, token, run.NewSink(1).Observe)
			require.Error(t, err)
			require.NoError(t, p.store.Release(in(p.s.org), thread, token))
		},
		"the process died holding the lease": func(t *testing.T, p *pgRunner, thread uuid.UUID) {
			p.accept(t, thread, time.Millisecond)
			time.Sleep(20 * time.Millisecond)
		},
	} {
		t.Run(name, func(t *testing.T) {
			p := newPgRunner(t)
			p.rt.Replies = []fakes.RuntimeReply{{Stream: stream(t, "tool_call")}}
			thread := p.oneShot(t)
			strand(t, p, thread)

			p.sweepAndReconcile(t)

			assert.Zero(t, p.runsOf(t, thread, "%"))
			assert.Empty(t, p.rt.Requests)
			left, err := p.store.PendingUnleased(in(p.s.org), time.Now(), 10)
			require.NoError(t, err)
			assert.Empty(t, left, "the reconciler is done with the thread")
		})
	}
}

func TestReconcile_ARunACrashLeftIsSettledFailed(t *testing.T) {
	p := newPgRunner(t)
	thread := p.oneShot(t)
	token := p.accept(t, thread, 50*time.Millisecond)
	ctx := in(p.s.org)
	_, err := p.store.StartRun(ctx, token, run.New(p.s.org, p.s.project, thread, p.s.version, time.Now()))
	require.NoError(t, err)
	time.Sleep(80 * time.Millisecond)

	p.sweepAndReconcile(t)

	assert.Equal(t, 1, p.runsOf(t, thread, "failed"))
	assert.Empty(t, p.rt.Requests)
}

func TestReconcile_APIAndWhatsAppMessagesStillRun(t *testing.T) {
	p := newPgRunner(t)
	for name, thread := range map[string]uuid.UUID{"api": p.thread(t, p.s), "dm": p.channelThread(t, p.s, "cht_Dm4Kp7Wx2Rt9Ya1c")} {
		p.say(t, p.s, thread)
		p.rt.Replies = []fakes.RuntimeReply{{Stream: stream(t, "plain_reply")}}

		p.sweepAndReconcile(t)

		assert.Equal(t, 1, p.runsOf(t, thread, "completed"), name)
	}
}
