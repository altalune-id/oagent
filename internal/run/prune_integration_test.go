//go:build integration

package run_test

import (
	"context"
	"strings"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"altalune.id/oagent/internal/run"
)

func visitorHash(c string) string { return strings.Repeat(c, 64) }

func (f *pgFixture) identified(t *testing.T, s scope, kind, value, age string) uuid.UUID {
	t.Helper()
	id := f.endUser(t, s)
	f.exec(t, `UPDATE `+f.schema+`.end_users SET created_at = now() - $2::interval WHERE id = $1`, id, age)
	f.exec(t, `INSERT INTO `+f.schema+`.end_user_identities (id, org_id, project_id, end_user_id, kind, value, created_at) VALUES ($1, $2, $3, $4, $5, $6, now())`,
		uuid.New(), s.org, s.project, id, kind, value)
	return id
}

func (f *pgFixture) idle(t *testing.T, s scope, kind, visitor string, actor uuid.UUID, age string) uuid.UUID {
	t.Helper()
	id := uuid.New()
	f.exec(t, `INSERT INTO `+f.schema+`.threads (id, public_id, org_id, project_id, agent_id, kind, visitor, external_key, actor_end_user_id, created_at, updated_at)
		VALUES ($1, $2, $3, $4, $5, $6, NULLIF($7, ''), $8, $9, now() - $10::interval, now() - $10::interval)`,
		id, "t"+id.String()[:12], s.org, s.project, s.agent, kind, visitor, id.String(), actor, age)
	return id
}

func (f *pgFixture) revoked(t *testing.T, s scope, widget uuid.UUID, hash string) {
	t.Helper()
	f.exec(t, `INSERT INTO `+f.schema+`.widget_revoked_visitors (org_id, project_id, widget_id, visitor_hash, revoked_at) VALUES ($1, $2, $3, $4, now())`,
		s.org, s.project, widget, hash)
}

func (f *pgFixture) has(t *testing.T, table, column string, v any) bool {
	t.Helper()
	return f.count(t, `SELECT count(*) FROM `+f.schema+`.`+table+` WHERE `+column+` = $1`, v) > 0
}

func TestStore_PruneDeletesOnlyIdleOpenAIAndAnonymousThreads(t *testing.T) {
	f := newPgFixture(t)
	s, other := f.seed(t), f.seed(t)
	store, reader := f.metered(t, 4)
	actor := f.identified(t, s, "api_user", "key:u1", "40 days")

	gone := map[string]uuid.UUID{
		"idle openai":    f.idle(t, s, "openai", "", actor, "31 days"),
		"idle anonymous": f.idle(t, s, "widget", "anonymous", actor, "31 days"),
	}
	f.say(t, s, gone["idle anonymous"])
	f.exec(t, `UPDATE `+f.schema+`.threads SET updated_at = now() - interval '31 days' WHERE id = $1`, gone["idle anonymous"])
	leased := f.idle(t, s, "widget", "anonymous", actor, "31 days")
	f.exec(t, `UPDATE `+f.schema+`.threads SET lease_owner = 'live', lease_until = now() + interval '1 minute' WHERE id = $1`, leased)
	lapsed := f.idle(t, s, "widget", "anonymous", actor, "31 days")
	f.exec(t, `UPDATE `+f.schema+`.threads SET lease_owner = 'dead', lease_until = now() - interval '1 minute' WHERE id = $1`, lapsed)
	gone["lapsed lease"] = lapsed
	kept := map[string]uuid.UUID{
		"live lease":           leased,
		"recent openai":        f.idle(t, s, "openai", "", actor, "29 days"),
		"recent anonymous":     f.idle(t, s, "widget", "anonymous", actor, "29 days"),
		"signed":               f.idle(t, s, "widget", "signed", actor, "31 days"),
		"preview":              f.idle(t, s, "widget", "preview", actor, "31 days"),
		"api":                  f.idle(t, s, "api", "", actor, "31 days"),
		"another org's openai": f.idle(t, other, "openai", "", f.endUser(t, other), "31 days"),
	}

	require.NoError(t, store.(run.Pruner).PruneThreads(in(s.org)))

	for name, id := range gone {
		assert.False(t, f.has(t, "threads", "id", id), name)
		assert.False(t, f.has(t, "messages", "thread_id", id), name)
	}
	for name, id := range kept {
		assert.True(t, f.has(t, "threads", "id", id), name)
	}
	assert.Equal(t, int64(len(gone)), counter(t, reader, "run.threads_pruned"))
}

func TestStore_PruneForgetsVisitorsWithoutThreads(t *testing.T) {
	f := newPgFixture(t)
	s := f.seed(t)
	widget := f.widget(t, s)
	threadless := f.identified(t, s, "widget_anon", visitorHash("a")+":x", "2 days")
	fresh := f.identified(t, s, "widget_anon", visitorHash("b")+":x", "1 minute")
	talking := f.identified(t, s, "widget_anon", visitorHash("c")+":x", "40 days")
	f.idle(t, s, "widget", "anonymous", talking, "1 day")
	signedIn := f.identified(t, s, "widget_sub", "sub-1", "40 days")
	leaving := f.identified(t, s, "widget_anon", visitorHash("d")+":x", "40 days")
	f.idle(t, s, "widget", "anonymous", leaving, "31 days")
	for _, c := range []string{"a", "b", "c", "d", "e"} {
		f.revoked(t, s, widget, visitorHash(c))
	}

	require.NoError(t, f.metricless(t).PruneThreads(in(s.org)))

	for name, id := range map[string]uuid.UUID{"old and threadless": threadless, "its last thread went": leaving} {
		assert.False(t, f.has(t, "end_users", "id", id), name)
	}
	for name, id := range map[string]uuid.UUID{"just created": fresh, "has a thread": talking, "not anonymous": signedIn} {
		assert.True(t, f.has(t, "end_users", "id", id), name)
	}
	for c, want := range map[string]bool{"a": false, "b": true, "c": true, "d": false, "e": false} {
		assert.Equal(t, want, f.has(t, "widget_revoked_visitors", "visitor_hash", visitorHash(c)), "revocation %s", c)
	}
}

func TestStore_PruneWorksThroughMoreThanOneBatch(t *testing.T) {
	f := newPgFixture(t)
	s := f.seed(t)
	f.exec(t, `INSERT INTO `+f.schema+`.threads (id, public_id, org_id, project_id, agent_id, kind, external_key, created_at, updated_at)
		SELECT gen_random_uuid(), 'p' || n, $1, $2, $3, 'openai', 'k' || n, now() - interval '31 days', now() - interval '31 days' FROM generate_series(1, 1200) n`,
		s.org, s.project, s.agent)

	require.NoError(t, f.metricless(t).PruneThreads(in(s.org)))

	assert.Zero(t, f.count(t, `SELECT count(*) FROM `+f.schema+`.threads`))
}

func (f *pgFixture) pruneBeside(t *testing.T, s scope, query string, args ...any) {
	t.Helper()
	tx, err := f.admin.BeginTx(t.Context(), nil)
	require.NoError(t, err)
	defer func() { _ = tx.Rollback() }()
	_, err = tx.ExecContext(t.Context(), query, args...)
	require.NoError(t, err)

	pruner := f.metricless(t)
	ctx, cancel := context.WithTimeout(in(s.org), 10*time.Second)
	defer cancel()
	done := make(chan error, 1)
	go func() { done <- pruner.PruneThreads(ctx) }()

	select {
	case err = <-done:
		require.NoError(t, tx.Commit())
	case <-time.After(2 * time.Second):
		assert.Fail(t, "the prune waited for the running transaction")
		require.NoError(t, tx.Commit())
		err = <-done
	}
	require.NoError(t, err)
}

func TestStore_PruneSkipsAThreadSomeoneHolds(t *testing.T) {
	f := newPgFixture(t)
	s := f.seed(t)
	actor := f.identified(t, s, "api_user", "key:u1", "40 days")
	held := f.idle(t, s, "openai", "", actor, "31 days")
	free := f.idle(t, s, "openai", "", actor, "31 days")

	f.pruneBeside(t, s, `SELECT 1 FROM `+f.schema+`.threads WHERE id = $1 FOR UPDATE`, held)

	assert.True(t, f.has(t, "threads", "id", held))
	assert.False(t, f.has(t, "threads", "id", free))
}

func TestStore_PruneKeepsAVisitorWhoIsComingBack(t *testing.T) {
	f := newPgFixture(t)
	s := f.seed(t)
	widget := f.widget(t, s)
	back := f.identified(t, s, "widget_anon", visitorHash("a")+":x", "2 days")
	id := uuid.New()

	f.pruneBeside(t, s, `INSERT INTO `+f.schema+`.threads
		(id, public_id, org_id, project_id, agent_id, kind, widget_id, visitor, external_key, actor_end_user_id, created_at, updated_at)
		VALUES ($1, 'back', $2, $3, $4, 'widget', $5, 'anonymous', 'main', $6, now(), now())`, id, s.org, s.project, s.agent, widget, back)

	assert.True(t, f.has(t, "end_users", "id", back))
	assert.True(t, f.has(t, "threads", "actor_end_user_id", back), "the new thread keeps its actor")
}
