//go:build integration

package run_test

import (
	"errors"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	sdkmetric "go.opentelemetry.io/otel/sdk/metric"

	"altalune.id/oagent/internal/run"
)

func (f *pgFixture) widget(t *testing.T, s scope) uuid.UUID {
	t.Helper()
	id := uuid.New()
	f.exec(t, `INSERT INTO `+f.schema+`.widgets (id, public_id, org_id, project_id, agent_id, name, enabled, allow_anonymous, allow_signed, direct_link, allowed_origins, daily_run_cap, config, created_at, updated_at)
		VALUES ($1, $2, $3, $4, $5, 'W', true, true, true, false, '{}', 100, '{}', now(), now())`, id, "g"+id.String()[:12], s.org, s.project, s.agent)
	return id
}

func visitorScope(widget uuid.UUID, visitor string) run.ThreadScope {
	return run.ThreadScope{Kind: run.ThreadKindWidget, WidgetID: widget, Visitor: visitor}
}

func (f *pgFixture) widgetThread(t *testing.T, s scope, widget uuid.UUID, visitor string) *run.Thread {
	t.Helper()
	th, err := f.store.UpsertThread(in(s.org), visitorScope(widget, visitor), s.project, s.agent, uuid.NewString(), f.endUser(t, s))
	require.NoError(t, err)
	return th
}

func TestStore_SameWidgetKeyForTwoActorsGivesTwoThreads(t *testing.T) {
	f := newPgFixture(t)
	s := f.seed(t)
	ctx := in(s.org)
	widget := f.widget(t, s)
	sc := visitorScope(widget, run.VisitorAnonymous)
	one, two := f.endUser(t, s), f.endUser(t, s)

	a, err := f.store.UpsertThread(ctx, sc, s.project, s.agent, "main", one)
	require.NoError(t, err)
	b, err := f.store.UpsertThread(ctx, sc, s.project, s.agent, "main", two)
	require.NoError(t, err)
	again, err := f.store.UpsertThread(ctx, sc, s.project, s.agent, "main", one)
	require.NoError(t, err)

	assert.NotEqual(t, a.ID, b.ID)
	assert.Equal(t, a.ID, again.ID)
	assert.Equal(t, run.VisitorAnonymous, a.Visitor)
	assert.Equal(t, widget, a.WidgetID)

	got, err := f.store.ThreadByKey(ctx, sc, s.agent, "main", two)
	require.NoError(t, err)
	assert.Equal(t, b.ID, got.ID)
	for name, miss := range map[string]struct {
		scope run.ThreadScope
		actor uuid.UUID
	}{
		"another actor":  {sc, f.endUser(t, s)},
		"another widget": {visitorScope(uuid.New(), run.VisitorAnonymous), one},
		"the key door":   {run.ThreadScope{Kind: run.ThreadKindAPI}, one},
	} {
		_, err = f.store.ThreadByKey(ctx, miss.scope, s.agent, "main", miss.actor)
		assert.True(t, run.IsThreadNotFoundError(err), "%s: %v", name, err)
	}
}

func (f *pgFixture) metered(t *testing.T, maxPerProject int) (run.Store, *sdkmetric.ManualReader) {
	t.Helper()
	reader := sdkmetric.NewManualReader()
	store := run.NewStore(f.pool, f.schema, "").WithMaxConcurrentPerProject(maxPerProject).
		WithMeter(sdkmetric.NewMeterProvider(sdkmetric.WithReader(reader)).Meter("test"))
	return store, reader
}

func TestClaim_AnonymousSubCapLeavesRoomForOtherThreads(t *testing.T) {
	f := newPgFixture(t)
	s := f.seed(t)
	ctx := in(s.org)
	widget := f.widget(t, s)
	store, reader := f.metered(t, 4)
	claim := func(thread uuid.UUID) run.ClaimResult {
		t.Helper()
		got, err := store.Claim(ctx, thread, uuid.NewString(), ttl)
		require.NoError(t, err)
		return got
	}
	for range 2 {
		require.Equal(t, run.Claimed, claim(f.widgetThread(t, s, widget, run.VisitorAnonymous).ID))
	}
	third := f.widgetThread(t, s, widget, run.VisitorAnonymous)
	assert.Equal(t, run.ProjectBusy, claim(third.ID))
	assert.Equal(t, 1, f.count(t, `SELECT count(*) FROM `+f.schema+`.threads WHERE id = $1 AND lease_owner IS NULL`, third.ID))
	assert.Equal(t, int64(1), counter(t, reader, "run.anonymous_busy_refused"))
	assert.Equal(t, run.Claimed, claim(f.thread(t, s)), "an API or dm thread claims while anonymous runs are at their sub-cap")
	assert.Equal(t, run.Claimed, claim(f.widgetThread(t, s, widget, run.VisitorSigned).ID))
	assert.Equal(t, run.ProjectBusy, claim(f.thread(t, s)), "the project cap still counts anonymous runs")
}

func TestClaim_AnonymousSubCapIsAtLeastOne(t *testing.T) {
	f := newPgFixture(t)
	s := f.seed(t)
	store, _ := f.metered(t, 1)
	got, err := store.Claim(in(s.org), f.widgetThread(t, s, f.widget(t, s), run.VisitorAnonymous).ID, "one", ttl)
	require.NoError(t, err)
	assert.Equal(t, run.Claimed, got)
}

func TestStore_DailyCapAdmitsOnlyTheRoomUnderRace(t *testing.T) {
	f := newPgFixture(t)
	s := f.seed(t)
	ctx := in(s.org)
	widget := f.widget(t, s)
	store, reader := f.metered(t, 200)
	const starts = 50
	threads := make([]uuid.UUID, starts)
	for i := range threads {
		threads[i] = f.widgetThread(t, s, widget, run.VisitorAnonymous).ID
	}
	f.exec(t, `INSERT INTO `+f.schema+`.widget_daily_runs (org_id, project_id, widget_id, day, runs) VALUES ($1, $2, $3, (now() AT TIME ZONE 'UTC')::date, 2)`,
		s.org, s.project, widget)
	quota := &run.RunQuota{WidgetID: widget, Cap: 3}

	var wg sync.WaitGroup
	errs := make([]error, starts)
	for i := range threads {
		wg.Go(func() {
			_, _, errs[i] = store.ClaimAndAppend(ctx, threads[i], uuid.NewString(), ttl, userMsg("hi", ""), quota)
		})
	}
	wg.Wait()

	admitted := 0
	for _, err := range errs {
		if err == nil {
			admitted++
			continue
		}
		refused, ok := errors.AsType[*run.DailyCapError](err)
		require.True(t, ok, "%v", err)
		assert.Positive(t, refused.RetryAfter)
		assert.LessOrEqual(t, refused.RetryAfter, 24*time.Hour)
	}
	assert.Equal(t, 1, admitted)
	assert.Equal(t, 3, f.count(t, `SELECT runs FROM `+f.schema+`.widget_daily_runs WHERE widget_id = $1`, widget))
	assert.Equal(t, 1, f.count(t, `SELECT count(*) FROM `+f.schema+`.messages`), "a refused start stores no message")
	assert.Equal(t, 1, f.count(t, `SELECT count(*) FROM `+f.schema+`.threads WHERE lease_owner IS NOT NULL`), "a refused start leaves no lease")
	assert.Equal(t, int64(starts-1), counter(t, reader, "run.daily_cap_refused"))
}

func TestStore_DailyCapCountsARepeatedKeyOnce(t *testing.T) {
	f := newPgFixture(t)
	s := f.seed(t)
	ctx := in(s.org)
	widget := f.widget(t, s)
	thread := f.widgetThread(t, s, widget, run.VisitorAnonymous).ID
	quota := &run.RunQuota{WidgetID: widget, Cap: 5}

	_, _, err := f.store.ClaimAndAppend(ctx, thread, "a", ttl, userMsg("first", "idem:k1"), quota)
	require.NoError(t, err)
	require.NoError(t, f.store.Release(ctx, thread, "a"))
	_, _, err = f.store.ClaimAndAppend(ctx, thread, "b", ttl, userMsg("first", "idem:k1"), quota)
	require.ErrorAs(t, err, new(*run.DuplicateMessageError))
	assert.Equal(t, 1, f.count(t, `SELECT runs FROM `+f.schema+`.widget_daily_runs WHERE widget_id = $1`, widget))

	_, _, err = f.store.ClaimAndAppend(ctx, thread, "r", ttl, userMsg("first", "idem:k1"), &run.RunQuota{WidgetID: widget, Cap: 1})
	require.ErrorAs(t, err, new(*run.DuplicateMessageError), "a retry of an accepted message is still a duplicate once the cap is used up")

	_, _, err = f.store.ClaimAndAppend(ctx, thread, "c", ttl, userMsg("second", ""), &run.RunQuota{WidgetID: widget, Cap: 0})
	require.ErrorAs(t, err, new(*run.DailyCapError), "a cap below one admits nothing")
}

func (f *pgFixture) metricless(t *testing.T) run.Pruner {
	t.Helper()
	return run.NewStore(f.pool, f.schema, "")
}

func TestSchema_AcceptsAWidgetApproval(t *testing.T) {
	f := newPgFixture(t)
	s := f.seed(t)
	thread := f.widgetThread(t, s, f.widget(t, s), run.VisitorSigned)
	runID := uuid.New()
	f.exec(t, `INSERT INTO `+f.schema+`.runs (id, public_id, org_id, project_id, thread_id, agent_version_id, status, started_at, created_at, updated_at) VALUES ($1, $2, $3, $4, $5, $6, 'completed', now(), now(), now())`,
		runID, "r"+runID.String()[:12], s.org, s.project, thread.ID, s.version)
	f.exec(t, `INSERT INTO `+f.schema+`.approvals (id, public_id, org_id, project_id, agent_id, run_id, thread_id, calls, preview, channel, raised_snapshot_hash,
		status, decided_by_kind, decided_by_id, decided_via, expires_at, created_at, decided_at)
		VALUES (gen_random_uuid(), 'w1', $1, $2, $3, $4, $5, '[{"tool":"t"}]', 'p', 'widget', '\x01', 'approved', 'end_user', 'e', 'widget', now(), now(), now())`,
		s.org, s.project, s.agent, runID, thread.ID)
}

func TestStore_VisitorRunsSeesOnlyThatVisitorOfThatWidget(t *testing.T) {
	f := newPgFixture(t)
	s := f.seed(t)
	ctx := in(s.org)
	widget := f.widget(t, s)
	identity := func(user uuid.UUID, kind, value string) {
		f.exec(t, `INSERT INTO `+f.schema+`.end_user_identities (id, org_id, project_id, end_user_id, kind, value, created_at) VALUES ($1, $2, $3, $4, $5, $6, now())`,
			uuid.New(), s.org, s.project, user, kind, value)
	}
	hash := strings.Repeat("a", 64)
	visitor, other := f.endUser(t, s), f.endUser(t, s)
	identity(visitor, "widget_anon", hash+":cart")
	identity(other, "widget_anon", strings.Repeat("b", 64))
	open := func(user uuid.UUID, status run.Status) uuid.UUID {
		th, err := f.store.UpsertThread(ctx, visitorScope(widget, run.VisitorAnonymous), s.project, s.agent, uuid.NewString(), user)
		require.NoError(t, err)
		id := uuid.New()
		f.exec(t, `INSERT INTO `+f.schema+`.runs (id, public_id, org_id, project_id, thread_id, agent_version_id, status, attempt, started_at, created_at, updated_at) VALUES ($1, $2, $3, $4, $5, $6, $7, 1, now(), now(), now())`,
			id, "r"+id.String()[:12], s.org, s.project, th.ID, s.version, string(status))
		return id
	}
	waiting := open(visitor, run.StatusAwaitingApproval)
	open(visitor, run.StatusCompleted)
	open(other, run.StatusAwaitingApproval)

	known, got, err := f.store.VisitorRuns(ctx, widget, run.VisitorIdentity{Kind: "widget_anon", Value: hash, Prefix: true})
	require.NoError(t, err)
	assert.True(t, known)
	assert.Equal(t, []uuid.UUID{waiting}, got)

	for name, v := range map[string]run.VisitorIdentity{
		"exact value without the actor": {Kind: "widget_anon", Value: hash},
		"another kind":                  {Kind: "widget_sub", Value: hash, Prefix: true},
		"an unknown visitor":            {Kind: "widget_anon", Value: strings.Repeat("c", 64), Prefix: true},
	} {
		known, got, err := f.store.VisitorRuns(ctx, widget, v)
		require.NoError(t, err, name)
		assert.False(t, known, name)
		assert.Empty(t, got, name)
	}
	known, _, err = f.store.VisitorRuns(ctx, uuid.New(), run.VisitorIdentity{Kind: "widget_anon", Value: hash, Prefix: true})
	require.NoError(t, err)
	assert.False(t, known, "another widget")
	known, _, err = f.store.VisitorRuns(in(uuid.New()), widget, run.VisitorIdentity{Kind: "widget_anon", Value: hash, Prefix: true})
	require.NoError(t, err)
	assert.False(t, known, "another org")
}
