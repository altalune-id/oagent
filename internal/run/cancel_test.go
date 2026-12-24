package run_test

import (
	"context"
	"encoding/json"
	"errors"
	"testing"
	"testing/synctest"
	"time"

	"github.com/google/uuid"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"altalune.id/oagent/apperror"
	"altalune.id/oagent/internal/kernel/queue"
	"altalune.id/oagent/internal/kernel/runtime"
	"altalune.id/oagent/internal/run"
	"altalune.id/oagent/internal/testutil/fakes"
)

type bus struct {
	listeners []queue.Listener
	sent      [][]byte
}

func (b *bus) Emit(ctx context.Context, bc queue.Broadcast, data any) error {
	raw, err := json.Marshal(data)
	if err != nil {
		return err
	}
	b.sent = append(b.sent, raw)
	for _, l := range b.listeners {
		if l.Broadcast == bc {
			if err := l.Handle(context.WithoutCancel(ctx), queue.Message{Data: raw}); err != nil {
				return err
			}
		}
	}
	return nil
}

type hookStore struct {
	*fakes.RunStore
	afterStart func(context.Context, *run.Run)
	stored     func(context.Context) error
}

func (h *hookStore) StartRun(ctx context.Context, token string, r *run.Run) ([]run.Message, error) {
	msgs, err := h.RunStore.StartRun(ctx, token, r)
	if err == nil && h.afterStart != nil {
		h.afterStart(ctx, r)
	}
	return msgs, err
}

func (h *hookStore) StoredResults(ctx context.Context, runID uuid.UUID) ([]run.StoredResult, error) {
	if h.stored != nil {
		return nil, h.stored(ctx)
	}
	return h.RunStore.StoredResults(ctx, runID)
}

func (f *svcFixture) service(store run.Store) *run.Service {
	return run.NewService(store, fakes.Transactor{}, apperror.NewReporter(nil, false).Unexpected).
		WithRuntime(f.rt).WithAgents(f.agents).WithProviders(f.providers).WithMCPServers(f.servers).WithSnapshots(f.snaps)
}

type outcome struct {
	run *run.Run
	err error
}

func (f *svcFixture) startBlocked(t *testing.T) <-chan outcome {
	t.Helper()
	f.say(t, "hello")
	f.rt.Replies = append(f.rt.Replies, fakes.RuntimeReply{Stream: cut(stream(t, "plain_reply")), Block: true})
	token := f.claim(t)
	done := make(chan outcome, 1)
	go func() {
		r, err := f.svc.Execute(f.ctx, f.thread, token)
		done <- outcome{r, err}
	}()
	synctest.Wait()
	require.Equal(t, 1, f.rt.Calls())
	return done
}

func requireCancelled(t *testing.T, got outcome) {
	t.Helper()
	require.NoError(t, got.err)
	require.NotNil(t, got.run)
	assert.Equal(t, run.StatusCancelled, got.run.Status)
}

func TestCancel_StopsALiveTurnAtOnce(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		f := newSvc(t)
		done := f.startBlocked(t)
		start := time.Now()
		require.NoError(t, f.svc.Cancel(f.ctx, f.store.AllRuns()[0].ID))
		requireCancelled(t, <-done)
		assert.Less(t, time.Since(start), time.Second)
	})
}

func TestCancel_BroadcastStopsTheTurnOnAnotherInstance(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		f := newSvc(t)
		b := &bus{listeners: f.svc.Listeners()}
		other := f.service(f.store).WithCancelBroadcast(b)
		done := f.startBlocked(t)
		id := f.store.AllRuns()[0].ID
		require.NoError(t, other.Cancel(f.ctx, id))
		requireCancelled(t, <-done)
		require.Len(t, b.sent, 1)
		assert.JSONEq(t, `{"orgId":"`+f.org.String()+`","runId":"`+id.String()+`"}`, string(b.sent[0]))
	})
}

func TestCancel_BroadcastAloneStopsNothing(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		f := newSvc(t)
		done := f.startBlocked(t)
		id := f.store.AllRuns()[0].ID
		b := &bus{listeners: f.svc.Listeners()}
		hear := func(org uuid.UUID) {
			require.NoError(t, b.Emit(f.ctx, run.CancelBroadcast, map[string]uuid.UUID{"orgId": org, "runId": id}))
			synctest.Wait()
			require.Empty(t, done, "the turn keeps running")
		}
		hear(f.org)
		f.store.Threads[f.thread].CancelRequested = true
		hear(uuid.New())
		require.NoError(t, b.Emit(f.ctx, run.CancelBroadcast, map[string]uuid.UUID{"orgId": f.org, "runId": id}))
		requireCancelled(t, <-done)
	})
}

func TestCancel_BeforeTheTurnStartsMakesNoRuntimeCall(t *testing.T) {
	f := newSvc(t)
	store := &hookStore{RunStore: f.store}
	svc := f.service(store)
	store.afterStart = func(ctx context.Context, r *run.Run) { require.NoError(t, svc.Cancel(ctx, r.ID)) }
	f.say(t, "hello")
	r, err := svc.Execute(f.ctx, f.thread, f.claim(t))
	requireCancelled(t, outcome{r, err})
	assert.Zero(t, f.rt.Calls())
}

func TestCancel_DuringTheBuildEndsTheRunCancelled(t *testing.T) {
	f := newSvc(t)
	store := &hookStore{RunStore: f.store}
	svc := f.service(store)
	store.stored = func(ctx context.Context) error {
		require.NoError(t, svc.Cancel(f.ctx, f.store.AllRuns()[0].ID))
		return context.Cause(ctx)
	}
	f.say(t, "hello")
	r, err := svc.Execute(f.ctx, f.thread, f.claim(t))
	requireCancelled(t, outcome{r, err})
	assert.Zero(t, f.rt.Calls())
}

func TestCancel_DuringTheRuntimeCallEndsTheRunCancelled(t *testing.T) {
	f := newSvc(t)
	f.rt.BeforeTurn = func() { require.NoError(t, f.svc.Cancel(f.ctx, f.store.AllRuns()[0].ID)) }
	f.say(t, "hello")
	r := f.execute(t, fakes.RuntimeReply{Err: context.Canceled})
	assert.Equal(t, run.StatusCancelled, r.Status)
}

func (f *svcFixture) lostSignal(t *testing.T) {
	t.Helper()
	f.rt.BeforeTurn = func() {
		f.rt.BeforeTurn = nil
		require.NoError(t, f.store.RequestCancel(f.ctx, f.thread, f.store.AllRuns()[0].ID))
	}
}

func (f *svcFixture) completesTheNextRun(t *testing.T, cancelled uuid.UUID) {
	t.Helper()
	f.say(t, "next")
	r := f.execute(t, fakes.RuntimeReply{Stream: stream(t, "plain_reply")})
	require.NotNil(t, r)
	assert.NotEqual(t, cancelled, r.ID)
	assert.Equal(t, run.StatusCompleted, r.Status)
}

func TestCancel_SurvivesAnInterruptedSettle(t *testing.T) {
	f := newSvc(t)
	f.say(t, "hello")
	f.lostSignal(t)
	r := f.execute(t, fakes.RuntimeReply{Stream: cut(stream(t, "plain_reply"))})
	require.Equal(t, run.StatusInterrupted, r.Status)
	require.True(t, f.store.Threads[f.thread].CancelRequested)

	calls := f.rt.Calls()
	got := f.execute(t)
	require.NotNil(t, got)
	assert.Equal(t, r.ID, got.ID)
	assert.Equal(t, run.StatusCancelled, got.Status)
	assert.Equal(t, calls, f.rt.Calls())
	assert.False(t, f.store.Threads[f.thread].CancelRequested)
	f.completesTheNextRun(t, r.ID)
}

func TestCancel_AnAwaitingSettleIsCancelledAtOnce(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		f := newSvc(t)
		a := f.withApprovals()
		f.say(t, "record lunch 25000")
		f.lostSignal(t)
		f.rt.Replies = append(f.rt.Replies, fakes.RuntimeReply{Stream: awaitStream(t, "call_1")})
		r := run.NewRunner(f.svc, f.store, runnerOpts())
		stop := startRunner(t, r)
		defer stop()
		start := time.Now()
		require.True(t, r.Offer(f.kick()))
		got := f.waitRun(t, func(r *run.Run) bool { return r.Status.Terminal() })
		assert.Equal(t, run.StatusCancelled, got.Status)
		assert.Less(t, time.Since(start), time.Second)
		assert.Equal(t, 1, f.rt.Calls())
		latest, err := a.Latest(f.ctx, got.ID)
		require.NoError(t, err)
		assert.Equal(t, "rejected", latest.Status)
		f.completesTheNextRun(t, got.ID)
	})
}

func TestCancel_AStaleFlagNeverReachesANewRun(t *testing.T) {
	f := newSvc(t)
	f.store.Threads[f.thread].CancelRequested = true
	f.completesTheNextRun(t, uuid.Nil)
}

func TestCancel_AnInterruptedRunExpiresItsUnrunApproval(t *testing.T) {
	f := newSvc(t)
	a := f.withApprovals()
	parked := f.await(t, a, "call_1")
	a.Decide(parked.ID, "approved", "")
	r := f.execute(t, fakes.RuntimeReply{Err: &runtime.BusyError{}})
	require.Equal(t, run.StatusInterrupted, r.Status)
	require.NoError(t, f.svc.Cancel(f.ctx, r.ID))
	latest, err := a.Latest(f.ctx, r.ID)
	require.NoError(t, err)
	assert.Equal(t, run.StatusCancelled, f.store.AllRuns()[0].Status)
	assert.Equal(t, "expired", latest.Status)

	f2 := newSvc(t)
	a2 := f2.withApprovals()
	parked = f2.await(t, a2, "call_1")
	a2.Decide(parked.ID, "approved", "")
	r = f2.execute(t, fakes.RuntimeReply{Err: &runtime.BusyError{}})
	f2.store.Threads[f2.thread].CancelRequested = true
	got := f2.execute(t)
	require.Equal(t, run.StatusCancelled, got.Status)
	latest, err = a2.Latest(f2.ctx, r.ID)
	require.NoError(t, err)
	assert.Equal(t, "expired", latest.Status, "the next claim's cancel expires it too")
}

type downBus struct{}

func (downBus) Emit(context.Context, queue.Broadcast, any) error { return errors.New("bus down") }

func TestCancel_AFailedBroadcastStillCancels(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		f := newSvc(t)
		done := f.startBlocked(t)
		id := f.store.AllRuns()[0].ID
		require.NoError(t, f.service(f.store).WithCancelBroadcast(downBus{}).Cancel(f.ctx, id))
		assert.True(t, f.store.Threads[f.thread].CancelRequested)
		require.NoError(t, f.svc.Cancel(f.ctx, id))
		requireCancelled(t, <-done)
	})
}

func TestCancel_ARunLeftBehindByACrashIsNeverResumed(t *testing.T) {
	f := newSvc(t)
	f.say(t, "hello")
	token := f.claim(t)
	r := run.New(f.org, f.project, f.thread, f.version.ID, time.Now())
	_, err := f.store.StartRun(f.ctx, token, r)
	require.NoError(t, err)
	require.NoError(t, f.store.Release(f.ctx, f.thread, token))

	require.NoError(t, f.svc.Cancel(f.ctx, r.ID))
	assert.True(t, f.store.Threads[f.thread].CancelRequested, "the cancel is saved for the sweep")

	reclaimed, err := f.store.Reclaim(f.ctx, f.thread)
	require.NoError(t, err)
	require.True(t, reclaimed)
	got, err := f.svc.Execute(f.ctx, f.thread, f.claim(t))
	requireCancelled(t, outcome{got, err})
	assert.Zero(t, f.rt.Calls())
}
