//go:build integration

package admin_test

import (
	"errors"
	"testing"

	"github.com/google/uuid"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"altalune.id/oagent/internal/admin"
	"altalune.id/oagent/internal/kernel/audit"
	"altalune.id/oagent/internal/kernel/db"
	"altalune.id/oagent/internal/kernel/limits"
	"altalune.id/oagent/internal/testutil/fakes"
	"altalune.id/oagent/internal/testutil/pgtest"
)

func TestSetLimit_FailedAuditRollsBackTheEdit(t *testing.T) {
	pool, admindb, schema := pgtest.MigratedRLS(t)
	sys, person := uuid.New(), uuid.New()
	_, err := admindb.ExecContext(t.Context(), `INSERT INTO `+schema+`.orgs (id, public_id, slug, name, created_at, updated_at, is_system) VALUES ($1, 'sys', 'system', 'System', now(), now(), true)`, sys)
	require.NoError(t, err)
	lim := limits.NewService(limits.NewStore(pool, schema, ""), limits.Config{Cloud: true})
	r := refs{orgs: map[string]uuid.UUID{}, users: map[string]uuid.UUID{userPublic: person}, projects: map[string]uuid.UUID{}}
	uow := db.NewTransactor(pool)
	overrides := func() int {
		var n int
		require.NoError(t, admindb.QueryRowContext(t.Context(), `SELECT count(*) FROM `+schema+`.limit_overrides WHERE subject_id = $1`, person).Scan(&n))
		return n
	}

	failing := admin.NewService(lim, r).WithAuditor(&fakes.Auditor{Err: errors.New("audit down")}, uow, systemOrg(sys))
	_, _, err = failing.SetLimit(t.Context(), admin.Target{UserID: userPublic}, string(limits.UserOrgsJoined), 9)
	require.Error(t, err)
	assert.Zero(t, overrides(), "the override rolled back with the audit row")

	w := audit.NewWriter(pool, schema, "")
	_, v, err := admin.NewService(lim, r).WithAuditor(w, uow, systemOrg(sys)).SetLimit(t.Context(), admin.Target{UserID: userPublic}, string(limits.UserOrgsJoined), 9)
	require.NoError(t, err)
	assert.Equal(t, int64(9), v)
	assert.Equal(t, 1, overrides())
	got, _, err := w.List(t.Context(), sys, audit.Cursor{}, 10)
	require.NoError(t, err)
	require.Len(t, got, 1)
	assert.Equal(t, "limit.set", got[0].Action)
	assert.Equal(t, audit.ActorSystem, got[0].ActorKind)
}
