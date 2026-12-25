package run_test

import (
	"testing"

	"github.com/google/uuid"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"altalune.id/oagent/apperror"
	"altalune.id/oagent/internal/kernel/runtime"
	"altalune.id/oagent/internal/run"
	"altalune.id/oagent/internal/testutil/fakes"
)

func newOneShot(t *testing.T) *svcFixture {
	t.Helper()
	f := newSvc(t)
	f.store.Kinds = map[uuid.UUID]string{f.thread: run.ThreadKindOpenAI}
	f.say(t, "hello")
	return f
}

// NOTE: request runs the turn as the POST that brought the message does, with a stream observing it.
func (f *svcFixture) request(t *testing.T, reply fakes.RuntimeReply) *run.Run {
	t.Helper()
	f.rt.Replies = append(f.rt.Replies, reply)
	token := f.claim(t)
	r, err := f.svc.ExecuteObserved(f.ctx, f.thread, token, run.NewSink(run.SinkCapacity).Observe)
	require.NoError(t, err)
	require.NoError(t, f.store.Release(f.ctx, f.thread, token))
	return r
}

// SECURITY: a client that got an error for this run has moved on, so a second attempt would repeat its side effects.
func TestOpenAIRun_ACutTurnFailsAndIsNeverResumed(t *testing.T) {
	for name, reply := range map[string]fakes.RuntimeReply{
		"cut stream":          {Stream: cut(stream(t, "plain_reply"))},
		"runtime unavailable": {Err: &runtime.BusyError{}},
	} {
		t.Run(name, func(t *testing.T) {
			f := newOneShot(t)

			r := f.request(t, reply)

			assert.Equal(t, run.StatusFailed, r.Status)
			assert.Equal(t, string(apperror.CodeRunRuntimeFailed), r.ErrorCode)
		})
	}
}

func TestOpenAIRun_ARunLeftByACrashFailsWithoutARuntimeCall(t *testing.T) {
	f := newSvc(t)
	f.say(t, "hello")
	first := f.execute(t, fakes.RuntimeReply{Stream: cut(stream(t, "plain_reply"))})
	require.Equal(t, run.StatusInterrupted, first.Status)
	f.store.Kinds = map[uuid.UUID]string{f.thread: run.ThreadKindOpenAI}

	r := f.execute(t)

	require.Equal(t, first.ID, r.ID)
	assert.Equal(t, run.StatusFailed, r.Status)
	assert.Len(t, f.rt.Requests, 1)
}

func TestOpenAIRun_AnApprovalCancelsTheRunAndAsksNobody(t *testing.T) {
	f := newOneShot(t)
	ra := &fakes.RunApprovals{}
	f.svc.WithApprovals(ra)

	r := f.request(t, fakes.RuntimeReply{Stream: awaitWith(t, 1, func(int, *string, map[string]any) {})})

	assert.Equal(t, run.StatusCancelled, r.Status)
	assert.Equal(t, string(apperror.CodeApprovalPending), r.ErrorCode)
	assert.Empty(t, ra.RaisedSoFar())
}

func TestOpenAIRun_AMessageNoRequestStartsIsDropped(t *testing.T) {
	f := newOneShot(t)
	token := f.claim(t)

	r, err := f.svc.Execute(f.ctx, f.thread, token)

	require.NoError(t, err)
	assert.Nil(t, r)
	assert.Empty(t, f.rt.Requests)
	pending, err := f.store.HasPending(f.ctx, f.thread)
	require.NoError(t, err)
	assert.False(t, pending)
}
