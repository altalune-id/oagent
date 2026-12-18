//go:build integration

package audit_test

import (
	"context"
	"database/sql"
	"errors"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"altalune.id/oagent/internal/kernel/audit"
	"altalune.id/oagent/internal/kernel/db"
	"altalune.id/oagent/internal/kernel/session"
	"altalune.id/oagent/internal/kernel/tenant"
	"altalune.id/oagent/internal/testutil/pgtest"
	"altalune.id/oagent/reqid"
)

type fixture struct {
	pool   db.Pool
	admin  *sql.DB
	schema string
	w      *audit.Writer
	orgA   uuid.UUID
	orgB   uuid.UUID
	user   uuid.UUID
}

func newFixture(t *testing.T) fixture {
	t.Helper()
	pool, admin, schema := pgtest.MigratedRLS(t)
	f := fixture{pool: pool, admin: admin, schema: schema, w: audit.NewWriter(pool, schema, ""), orgA: uuid.New(), orgB: uuid.New(), user: uuid.New()}
	_, err := admin.ExecContext(t.Context(), `INSERT INTO `+schema+`.users (id, public_id, email, created_at, updated_at) VALUES ($1, 'usr_ada', 'ada@example.com', now(), now())`, f.user)
	require.NoError(t, err)
	return f
}

func (f fixture) count(t *testing.T, org uuid.UUID) int {
	t.Helper()
	var n int
	require.NoError(t, f.admin.QueryRowContext(t.Context(), `SELECT count(*) FROM `+f.schema+`.audit_events WHERE org_id = $1`, org).Scan(&n))
	return n
}

func (f fixture) list(t *testing.T, org uuid.UUID) []audit.Entry {
	t.Helper()
	got, _, err := f.w.List(t.Context(), org, audit.Cursor{}, 50)
	require.NoError(t, err)
	return got
}

func TestRecord_JoinsCallerTx(t *testing.T) {
	f := newFixture(t)
	ctx := tenant.WithOrg(t.Context(), f.orgA)
	boom := errors.New("boom")
	err := db.RunInTx(ctx, f.pool, func(ctx context.Context) error {
		require.NoError(t, f.w.Record(ctx, audit.Event{OrgID: f.orgA, Action: "member.added", TargetKind: "membership", TargetID: "mem_1"}))
		return boom
	})
	require.ErrorIs(t, err, boom)
	assert.Zero(t, f.count(t, f.orgA), "the caller's rollback removes the row")

	require.NoError(t, db.RunInTx(ctx, f.pool, func(ctx context.Context) error {
		return f.w.Record(ctx, audit.Event{OrgID: f.orgA, Action: "member.added", TargetKind: "membership", TargetID: "mem_1"})
	}))
	assert.Equal(t, 1, f.count(t, f.orgA))
}

func TestRecord_RefusesOutsideUnitOfWork(t *testing.T) {
	f := newFixture(t)
	err := f.w.Record(tenant.WithOrg(t.Context(), f.orgA), audit.Event{OrgID: f.orgA, Action: "org.updated"})
	_, ok := errors.AsType[*audit.NoUnitOfWorkError](err)
	assert.True(t, ok, "got %v", err)
	assert.Zero(t, f.count(t, f.orgA))
}

func TestRecord_RefusesOtherOrg(t *testing.T) {
	f := newFixture(t)
	err := db.RunInTx(tenant.WithOrg(t.Context(), f.orgA), f.pool, func(ctx context.Context) error {
		return f.w.Record(ctx, audit.Event{OrgID: f.orgB, Action: "org.updated"})
	})
	require.ErrorIs(t, err, db.ErrTenantMismatch)
	assert.Zero(t, f.count(t, f.orgA))
	assert.Zero(t, f.count(t, f.orgB))
}

func TestRecord_RefusesEventForAnotherOrgThanTheContext(t *testing.T) {
	f := newFixture(t)
	err := db.RunInTx(t.Context(), f.pool, func(ctx context.Context) error {
		return f.w.Record(tenant.WithOrg(ctx, f.orgA), audit.Event{OrgID: f.orgB, Action: "org.updated"})
	})
	require.ErrorIs(t, err, db.ErrTenantMismatch)
	assert.Zero(t, f.count(t, f.orgB))
}

func TestRecord_ActorFromPrincipal(t *testing.T) {
	f := newFixture(t)
	key, keyOrg := uuid.New(), uuid.New()
	_, err := f.admin.ExecContext(t.Context(), `INSERT INTO `+f.schema+`.orgs (id, public_id, slug, name, created_at, updated_at) VALUES ($1, 'org_k', 'k', 'K', now(), now())`, keyOrg)
	require.NoError(t, err)
	_, err = f.admin.ExecContext(t.Context(), `INSERT INTO `+f.schema+`.api_keys (id, org_id, kind, all_projects, name, secret_hash, secret_hint, created_at) VALUES ($1, $2, 'org', true, 'k', '\x01', 'abcd', now())`, key, keyOrg)
	require.NoError(t, err)
	cases := []struct {
		name      string
		org       uuid.UUID
		principal *session.Principal
		kind      audit.ActorKind
		actorID   uuid.UUID
		email     string
		publicID  string
	}{
		{"user", uuid.New(), &session.Principal{UserID: f.user, Email: "ada@example.com", Source: session.SourceLocal}, audit.ActorUser, f.user, "ada@example.com", "usr_ada"},
		{"staff in support", uuid.New(), &session.Principal{UserID: f.user, Email: "ada@example.com", Source: session.SourceOIDC,
			Support: &session.Support{OrgID: uuid.New(), Mode: session.SupportRead, ExpiresAt: time.Now().Add(time.Hour)}}, audit.ActorStaff, f.user, "ada@example.com", "usr_ada"},
		{"api key", keyOrg, &session.Principal{KeyID: key, KeyHint: "abcd", Source: session.SourceAPIKey}, audit.ActorAPIKey, key, "", "abcd"},
		{"basic", uuid.New(), &session.Principal{Source: session.SourceBasic}, audit.ActorSystem, uuid.Nil, "", ""},
		{"no principal", uuid.New(), nil, audit.ActorSystem, uuid.Nil, "", ""},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			org := tc.org
			ctx := reqid.WithContext(tenant.WithOrg(t.Context(), org), "req-1")
			if tc.principal != nil {
				ctx = session.PrincipalInto(ctx, *tc.principal)
			}
			require.NoError(t, db.RunInTx(ctx, f.pool, func(ctx context.Context) error {
				return f.w.Record(ctx, audit.Event{OrgID: org, Action: "org.updated", TargetKind: "org", TargetID: "org_1", Reason: "why", Detail: map[string]string{"name": "Acme"}})
			}))
			got := f.list(t, org)
			require.Len(t, got, 1)
			e := got[0]
			assert.Equal(t, tc.kind, e.ActorKind)
			assert.Equal(t, tc.actorID, e.ActorID)
			assert.Equal(t, tc.email, e.ActorEmail)
			assert.Equal(t, tc.publicID, e.ActorPublicID)
			assert.Equal(t, "req-1", e.RequestID)
			assert.Equal(t, "org.updated", e.Action)
			assert.Equal(t, "org", e.TargetKind)
			assert.Equal(t, "org_1", e.TargetID)
			assert.Equal(t, "why", e.Reason)
			assert.Equal(t, map[string]string{"name": "Acme"}, e.Detail)
			assert.Len(t, e.PublicID, 21)
			assert.Equal(t, time.UTC, e.OccurredAt.Location())
		})
	}
}

func TestList_PagesNewestFirst(t *testing.T) {
	f := newFixture(t)
	same := time.Date(2026, 12, 1, 10, 0, 0, 0, time.UTC)
	for _, row := range []struct {
		id string
		at time.Time
	}{{"e_a", same}, {"e_b", same}, {"e_c", same}, {"e_new", same.Add(time.Hour)}, {"e_old", same.Add(-time.Hour)}} {
		_, err := f.admin.ExecContext(t.Context(), `INSERT INTO `+f.schema+`.audit_events (id, public_id, org_id, actor_kind, action, occurred_at) VALUES ($1, $2, $3, 'system', 'org.updated', $4)`,
			uuid.New(), row.id, f.orgA, row.at)
		require.NoError(t, err)
	}
	_, err := f.admin.ExecContext(t.Context(), `INSERT INTO `+f.schema+`.audit_events (id, public_id, org_id, actor_kind, action, occurred_at) VALUES ($1, 'e_other', $2, 'system', 'org.updated', $3)`,
		uuid.New(), f.orgB, same)
	require.NoError(t, err)

	var seen []string
	after := audit.Cursor{}
	for range 5 {
		page, next, err := f.w.List(t.Context(), f.orgA, after, 2)
		require.NoError(t, err)
		for _, e := range page {
			seen = append(seen, e.PublicID)
		}
		if next == (audit.Cursor{}) {
			break
		}
		after = next
	}
	assert.Equal(t, []string{"e_new", "e_c", "e_b", "e_a", "e_old"}, seen, "newest first, ties by public id, no row twice, none of another org")
}
