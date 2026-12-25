package run_test

import (
	"testing"

	"github.com/google/uuid"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"altalune.id/oagent/internal/kernel/runtime"
	"altalune.id/oagent/internal/run"
	"altalune.id/oagent/internal/testutil/fakes"
)

func withHelper(f *svcFixture, prices *run.Prices) {
	f.version.HelperModel, f.version.MaxCostCents = "gpt-4o-mini", 50
	f.providers.Models[f.provider]["gpt-4o-mini"] = run.ResolvedModel{BaseURL: "https://llm.example.com/v1", APIKey: "sk-helper", Prices: prices}
}

func helperPrices() *run.Prices {
	return &run.Prices{Input: new(int64(150_000)), Output: new(int64(600_000)), CacheRead: new(int64(75_000)), CacheWrite: new(int64(0))}
}

func TestSummarize_SentWithThePricedHelperForEveryChatKind(t *testing.T) {
	for _, kind := range []string{"dm", "group", run.ThreadKindAPI, run.ThreadKindWidget} {
		t.Run(kind, func(t *testing.T) {
			f := newSvc(t)
			withHelper(f, helperPrices())
			f.store.Kinds = map[uuid.UUID]string{f.thread: kind}
			f.say(t, "hello")
			f.execute(t, fakes.RuntimeReply{Stream: stream(t, "plain_reply")})
			req := f.rt.LastRequest()
			assert.True(t, req.Summarize)
			require.NotNil(t, req.Agent.HelperModel)
			assert.Equal(t, "gpt-4o-mini", req.Agent.HelperModel.ModelID)
			assert.Equal(t, &runtime.Prices{Input: 150_000, Output: 600_000, CacheRead: 75_000}, req.Limits.Budget.HelperPrices)
		})
	}
}

func TestSummarize_WithoutASeparateHelperUsesTheMainModel(t *testing.T) {
	f := newSvc(t)
	f.version.MaxCostCents = 50
	f.say(t, "hello")
	r := f.execute(t, fakes.RuntimeReply{Stream: stream(t, "plain_reply")})
	req := f.rt.LastRequest()
	assert.True(t, req.Summarize)
	assert.Nil(t, req.Agent.HelperModel)
	assert.Equal(t, r.Prices.Input, r.Prices.HelperInput)
}

func TestSummarize_NeverForAOneShotThread(t *testing.T) {
	f := newOneShot(t)
	withHelper(f, helperPrices())
	f.request(t, fakes.RuntimeReply{Stream: stream(t, "plain_reply")})
	req := f.rt.LastRequest()
	assert.False(t, req.Summarize)
	assert.Nil(t, req.Agent.HelperModel)
}

func TestSummarize_NeverWithAHelperThePricedRunCannotPrice(t *testing.T) {
	f := newSvc(t)
	withHelper(f, nil)
	f.say(t, "hello")
	f.execute(t, fakes.RuntimeReply{Stream: stream(t, "plain_reply")})
	req := f.rt.LastRequest()
	assert.False(t, req.Summarize)
	assert.Nil(t, req.Agent.HelperModel)
	assert.Nil(t, req.Limits.Budget.HelperPrices)
}

func TestSummarize_SentAgainWhenAnApprovalResumes(t *testing.T) {
	f := newSvc(t)
	withHelper(f, helperPrices())
	a := f.withApprovals()
	parked := f.await(t, a, "call_1")
	a.Decide(parked.ID, "approved", "")
	f.execute(t, fakes.RuntimeReply{Stream: stream(t, "plain_reply")})
	req := f.rt.LastRequest()
	require.Equal(t, runtime.InputResume, req.Input.Kind)
	assert.True(t, req.Summarize)
	require.NotNil(t, req.Agent.HelperModel, "the helper is resolved again for the resume")
	assert.Equal(t, "sk-helper", req.Agent.HelperModel.APIKey)
}
