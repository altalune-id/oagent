package run

import (
	"context"
	"fmt"

	"github.com/go-jet/jet/v2/postgres"
	"github.com/go-jet/jet/v2/qrm"

	"altalune.id/oagent/internal/kernel/db"
	"altalune.id/oagent/internal/kernel/tenant"
)

const pruneBatch = 500

var _ Pruner = (*postgresStore)(nil)

// PruneThreads implements Pruner: idle openai and anonymous widget threads, then the anonymous end users and revocations they leave behind.
func (s *postgresStore) PruneThreads(ctx context.Context) error {
	n, err := s.pruneInBatches(ctx, `DELETE FROM #threads WHERE id IN (
		SELECT id FROM #threads
		WHERE org_id = #org AND (kind = 'openai' OR visitor = 'anonymous') AND updated_at < now() - interval '30 days'
			AND (lease_until IS NULL OR lease_until <= now())
		LIMIT #batch FOR UPDATE SKIP LOCKED)`)
	if s.pruned != nil && n > 0 {
		s.pruned.Add(ctx, n)
	}
	if err != nil {
		return fmt.Errorf("run.postgres: prune threads: %w", err)
	}
	// SECURITY: only an end user known by nothing but an anonymous visitor identity goes.
	if _, err := s.pruneInBatches(ctx, `DELETE FROM #end_users WHERE id IN (
		SELECT u.id FROM #end_users u
		WHERE u.org_id = #org AND u.created_at < now() - interval '1 day'
			AND EXISTS (SELECT 1 FROM #identities i WHERE i.end_user_id = u.id AND i.kind = 'widget_anon')
			AND NOT EXISTS (SELECT 1 FROM #identities i WHERE i.end_user_id = u.id AND i.kind <> 'widget_anon')
			AND NOT EXISTS (SELECT 1 FROM #threads t WHERE t.org_id = #org AND t.actor_end_user_id = u.id)
		LIMIT #batch FOR UPDATE OF u SKIP LOCKED)`); err != nil {
		return fmt.Errorf("run.postgres: prune anonymous end users: %w", err)
	}
	// SECURITY: a revocation stays while any end user still starts with its hash.
	if _, err := s.pruneInBatches(ctx, `DELETE FROM #revoked WHERE (widget_id, visitor_hash) IN (
		SELECT r.widget_id, r.visitor_hash FROM #revoked r
		WHERE r.org_id = #org AND NOT EXISTS (
			SELECT 1 FROM #identities i WHERE i.project_id = r.project_id AND i.kind = 'widget_anon' AND left(i.value, 64) = r.visitor_hash)
		LIMIT #batch)`); err != nil {
		return fmt.Errorf("run.postgres: prune revocations: %w", err)
	}
	return nil
}

func (s *postgresStore) pruneInBatches(ctx context.Context, query string) (int64, error) {
	tc, err := tenant.From(ctx)
	if err != nil {
		return 0, err
	}
	stmt := postgres.RawStatement(s.tables.Replace(query), postgres.RawArgs{"#org": tc.OrgID, "#batch": pruneBatch})
	var total int64
	for {
		var n int64
		err := db.Write(ctx, s.pool, func(q qrm.DB) error {
			n, err = rowsOf(stmt.ExecContext(ctx, q))
			return err
		})
		total += n
		if err != nil || n < pruneBatch {
			return total, err
		}
	}
}
