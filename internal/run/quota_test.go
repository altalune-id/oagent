package run_test

import (
	"context"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	sdkmetric "go.opentelemetry.io/otel/sdk/metric"

	"altalune.id/oagent/apperror"
	"altalune.id/oagent/internal/kernel/ratelimit/memory"
	"altalune.id/oagent/internal/run"
	"altalune.id/oagent/internal/testutil/fakes"
)

func TestRateCap_AnonymousShareNeverSpendsTheProjects(t *testing.T) {
	reader := sdkmetric.NewManualReader()
	limit := run.RateCap{Limiter: memory.New(100), PerMinute: 4}.
		WithMeter(sdkmetric.NewMeterProvider(sdkmetric.WithReader(reader)).Meter("test"))
	project, ctx := uuid.New(), context.Background()
	for range 2 {
		require.NoError(t, limit.AllowFor(ctx, project, run.VisitorAnonymous))
	}
	for range 20 {
		require.True(t, run.IsRateLimitedError(limit.AllowFor(ctx, project, run.VisitorAnonymous)))
	}
	assert.Equal(t, int64(20), counter(t, reader, "run.anonymous_rate_refused"))
	require.NoError(t, limit.AllowFor(ctx, project, ""), "a dm turn still passes")
	require.NoError(t, limit.AllowFor(ctx, project, run.VisitorSigned), "the refused posts spent nothing")
	require.True(t, run.IsRateLimitedError(limit.AllowFor(ctx, project, "")), "the accepted anonymous runs did count")
}

func TestRateCap_AnonymousShareIsAtLeastOne(t *testing.T) {
	limit := run.RateCap{Limiter: memory.New(100), PerMinute: 1}
	require.NoError(t, limit.AllowFor(context.Background(), uuid.New(), run.VisitorAnonymous))
}

func TestRun_AnonymousRunSpendsTheShare(t *testing.T) {
	f := newVisitorSvc(t, run.VisitorAnonymous)
	f.svc.WithRateCap(run.RateCap{Limiter: memory.New(100), PerMinute: 2})
	f.say(t, "one")
	f.execute(t, fakes.RuntimeReply{Stream: stream(t, "plain_reply")})
	f.say(t, "two")
	token := f.claim(t)
	_, err := f.svc.Execute(f.ctx, f.thread, token)
	assert.True(t, run.IsRateLimitedError(err), "%v", err)
}

func TestDailyCapError_MapsToItsCode(t *testing.T) {
	err := &run.DailyCapError{RetryAfter: time.Hour}
	ae, ok := apperror.AsAppError(err)
	require.True(t, ok)
	assert.Equal(t, apperror.CodeWidgetDailyCap, ae.Code())
	assert.True(t, run.IsExpectedError(err))
}
