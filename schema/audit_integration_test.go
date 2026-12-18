//go:build integration

package schema_test

import (
	"context"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"altalune.id/oagent/internal/kernel/db"
	"altalune.id/oagent/internal/kernel/tenant"
	"altalune.id/oagent/internal/testutil/pgtest"
)

// SECURITY: the service role may read and insert its org's audit rows, never change or remove one, even within its own scope.
func TestAuditEvents_AppendOnly(t *testing.T) {
	svc, admin, schemaName := pgtest.MigratedRLS(t)
	table := schemaName + ".audit_events"
	org := uuid.New()
	_, err := admin.ExecContext(t.Context(), `INSERT INTO `+table+` (id, public_id, org_id, actor_kind, action, occurred_at) VALUES ($1, 'e1', $2, 'system', 'org.updated', $3)`,
		uuid.New(), org, time.Now().UTC())
	require.NoError(t, err)

	scoped := tenant.Into(t.Context(), tenant.Context{OrgID: org})
	for _, stmt := range []string{
		`UPDATE ` + table + ` SET action = 'tampered' WHERE org_id = $1`,
		`DELETE FROM ` + table + ` WHERE org_id = $1`,
	} {
		err := db.RunInTx(scoped, svc, func(ctx context.Context) error {
			tx, _ := db.CurrentTx(ctx)
			res, err := tx.ExecContext(ctx, stmt, org)
			if err != nil {
				return err
			}
			n, err := res.RowsAffected()
			require.NoError(t, err)
			assert.Zero(t, n, "%s touches no row", stmt)
			return nil
		})
		require.NoError(t, err, stmt)
	}
	for _, stmt := range []string{
		`UPDATE ` + table + ` SET action = 'tampered'`,
		`DELETE FROM ` + table,
	} {
		_, err := admin.ExecContext(t.Context(), stmt)
		assert.ErrorContains(t, err, "append-only", "%s is refused by the trigger even for a role that bypasses row level security", stmt)
	}
	_, err = admin.ExecContext(t.Context(), `TRUNCATE `+table)
	assert.ErrorContains(t, err, "append-only", "TRUNCATE is refused for every role")
	var action string
	require.NoError(t, admin.QueryRowContext(t.Context(), `SELECT action FROM `+table).Scan(&action))
	assert.Equal(t, "org.updated", action)
}
