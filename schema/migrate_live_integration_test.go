//go:build integration

package schema_test

import (
	"context"
	"database/sql"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"altalune.id/oagent/internal/testutil/pgtest"
	"altalune.id/oagent/migrator"
	"altalune.id/oagent/schema"
)

const beforeWidgets = 47

func awaitBlockedMigration(t *testing.T, db *sql.DB, schemaName string) {
	t.Helper()
	require.Eventually(t, func() bool {
		var n int
		err := db.QueryRowContext(t.Context(), `SELECT count(*) FROM pg_locks l JOIN pg_class c ON c.oid = l.relation
			JOIN pg_namespace n ON n.oid = c.relnamespace WHERE n.nspname = $1 AND NOT l.granted`, schemaName).Scan(&n)
		return err == nil && n > 0
	}, 4*time.Second, 20*time.Millisecond, "the migration never waited for the running transaction")
}

// SECURITY: a deploy migrates while runs write, so a migration must never deadlock with them.
func TestMigrations_DoNotDeadlockWithARunningWrite(t *testing.T) {
	touchThread := `UPDATE threads SET updated_at = now() WHERE id = $1`
	touchApproval := `UPDATE approvals SET preview = preview WHERE thread_id = $1`
	for name, order := range map[string][]string{
		"a settling run writes the thread, then the approval": {touchThread, touchApproval},
		"a decision writes the approval, then the thread":     {touchApproval, touchThread},
	} {
		t.Run(name, func(t *testing.T) {
			h := pgtest.New(t)
			db := h.OpenDB(t)
			cfg := migrator.Config{Schema: h.Schema}
			require.NoError(t, schema.MigrateUp(t.Context(), db, cfg))
			require.NoError(t, schema.MigrateDownTo(t.Context(), db, cfg, beforeWidgets))
			s := seedRunScope(t, db)
			thread := s.thread(t, db, "live")
			run, err := s.run(db, t, thread, "awaiting_approval")
			require.NoError(t, err)
			require.NoError(t, s.approval(db, t, thread, run, pending("api")))

			tx, err := db.BeginTx(t.Context(), nil)
			require.NoError(t, err)
			defer func() { _ = tx.Rollback() }()
			_, err = tx.ExecContext(t.Context(), order[0], thread)
			require.NoError(t, err)

			migrated := make(chan error, 1)
			go func() { migrated <- schema.MigrateUp(context.WithoutCancel(t.Context()), db, cfg) }()
			awaitBlockedMigration(t, db, h.Schema)

			_, err = tx.ExecContext(t.Context(), order[1], thread)
			assert.NoError(t, err, "the running transaction goes on")
			if err == nil {
				assert.NoError(t, tx.Commit())
			} else {
				_ = tx.Rollback()
			}
			assert.NoError(t, <-migrated, "the migration goes on")
		})
	}
}

func TestMigrations_IndexBuildsLockOneTableAtATimeAndResume(t *testing.T) {
	h := pgtest.New(t)
	db := h.OpenDB(t)
	cfg := migrator.Config{Schema: h.Schema}
	require.NoError(t, schema.MigrateUp(t.Context(), db, cfg))
	latest, err := schema.New(cfg).TargetVersion()
	require.NoError(t, err)
	require.NoError(t, schema.MigrateDownTo(t.Context(), db, cfg, latest-1))

	// NOTE: two connections, one of them held like the boot migration lock.
	migDB, err := migrator.Open(t.Context(), h.DSN, cfg)
	require.NoError(t, err)
	t.Cleanup(func() { _ = migDB.Close() })
	lock, err := migDB.Conn(t.Context())
	require.NoError(t, err)
	defer func() { _ = lock.Close() }()
	_, err = lock.ExecContext(t.Context(), `SELECT pg_advisory_lock(hashtext($1))`, "migrate-test:"+uuid.NewString())
	require.NoError(t, err)

	writer, err := db.BeginTx(t.Context(), nil)
	require.NoError(t, err)
	defer func() { _ = writer.Rollback() }()
	_, err = writer.ExecContext(t.Context(), `LOCK TABLE end_user_identities IN ROW EXCLUSIVE MODE`)
	require.NoError(t, err)

	ctx, cancel := context.WithTimeout(t.Context(), 30*time.Second)
	defer cancel()
	migrated := make(chan error, 1)
	go func() { migrated <- schema.MigrateUp(ctx, migDB, cfg) }()
	awaitBlockedMigration(t, db, h.Schema)

	var held int
	require.NoError(t, db.QueryRowContext(t.Context(), `SELECT count(*) FROM pg_locks l JOIN pg_class c ON c.oid = l.relation
		JOIN pg_namespace n ON n.oid = c.relnamespace WHERE n.nspname = $1 AND l.granted AND l.mode = 'ShareLock'`, h.Schema).Scan(&held))
	assert.Zero(t, held, "no earlier table stays locked while the next one waits")

	require.ErrorContains(t, <-migrated, "lock timeout")
	var timeout string
	require.NoError(t, migDB.QueryRowContext(t.Context(), `SHOW lock_timeout`).Scan(&timeout))
	assert.Equal(t, "0", timeout, "a failed statement leaves no setting on the connection")
	ok, err := schema.New(cfg).IsUpToDate(t.Context(), db)
	require.NoError(t, err)
	assert.False(t, ok)

	require.NoError(t, writer.Rollback())
	require.NoError(t, schema.MigrateUp(ctx, migDB, cfg), "a second run finishes what the first began")
	require.NoError(t, migDB.QueryRowContext(t.Context(), `SHOW lock_timeout`).Scan(&timeout))
	assert.Equal(t, "0", timeout)
	for _, name := range []string{
		"messages_run_idx", "messages_speaker_idx", "threads_actor_idx", "end_user_identities_end_user_idx", "approvals_requester_idx",
	} {
		var found int
		require.NoError(t, db.QueryRowContext(t.Context(), `SELECT count(*) FROM pg_indexes WHERE schemaname = $1 AND indexname = $2`,
			h.Schema, name).Scan(&found))
		assert.Equal(t, 1, found, name)
	}
}
