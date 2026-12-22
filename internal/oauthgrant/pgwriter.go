package oauthgrant

import (
	"context"
	"database/sql"
	"fmt"
	"strings"
	"time"

	"github.com/go-jet/jet/v2/postgres"
	"github.com/go-jet/jet/v2/qrm"
	"github.com/google/uuid"

	"altalune.id/oagent/internal/kernel/db"
	"altalune.id/oagent/internal/kernel/tenant"
	"altalune.id/oagent/schema/entity"
)

// SavePending stores a started connect in its own org.
func (s *postgresStore) SavePending(ctx context.Context, p *Pending) error {
	tc, err := tenant.From(ctx)
	if err != nil {
		return err
	}
	if p.OrgID != tc.OrgID {
		// SECURITY: without RLS in force, a row naming another org would otherwise land in it.
		return &NotFoundError{}
	}
	t := s.pending
	stmt := t.INSERT(t.AllColumns).VALUES(
		p.ID, p.OrgID, p.ProjectID, p.UserID, postgres.Bytea(p.SessionHash), postgres.Bytea(p.StateHash), postgres.Bytea(p.VerifierSealed),
		p.Nonce, p.Issuer, p.ClientID, p.Resource, strings.Join(p.Scopes, " "), p.Permission,
		string(p.Target.Kind), p.Target.Ref, p.ReturnPath, p.ExpiresAt.UTC(), p.CreatedAt.UTC(),
	)
	err = db.Write(ctx, s.pool, func(q qrm.DB) error {
		_, execErr := stmt.ExecContext(ctx, q)
		return execErr
	})
	if err != nil {
		return fmt.Errorf("oauthgrant.postgres: SavePending: %w", err)
	}
	return nil
}

// SweepPending deletes the org's pending rows that expired at or before now.
func (s *postgresStore) SweepPending(ctx context.Context, now time.Time) error {
	tc, err := tenant.From(ctx)
	if err != nil {
		return err
	}
	t := s.pending
	stmt := t.DELETE().WHERE(t.OrgID.EQ(postgres.UUID(tc.OrgID)).AND(t.ExpiresAt.LT_EQ(postgres.TimestampzT(now.UTC()))))
	err = db.Write(ctx, s.pool, func(q qrm.DB) error {
		_, execErr := stmt.ExecContext(ctx, q)
		return execErr
	})
	if err != nil {
		return fmt.Errorf("oauthgrant.postgres: SweepPending: %w", err)
	}
	return nil
}

// TakePending deletes the pending row id of the org on ctx and returns it, so it is used once.
func (s *postgresStore) TakePending(ctx context.Context, id uuid.UUID) (*Pending, error) {
	tc, err := tenant.From(ctx)
	if err != nil {
		return nil, err
	}
	t := s.pending
	stmt := t.DELETE().
		WHERE(t.ID.EQ(postgres.UUID(id)).AND(t.OrgID.EQ(postgres.UUID(tc.OrgID)))).
		RETURNING(t.AllColumns)
	var row pendingRow
	err = db.Write(ctx, s.pool, func(q qrm.DB) error { return stmt.QueryContext(ctx, q, &row) })
	if err != nil {
		if db.IsNoRows(err) {
			return nil, &NotFoundError{}
		}
		return nil, fmt.Errorf("oauthgrant.postgres: TakePending: %w", err)
	}
	return row.toPending(), nil
}

// Save inserts a grant or replaces every column of the one already on its target but its identity.
func (s *postgresStore) Save(ctx context.Context, g *Grant) error {
	tc, err := tenant.From(ctx)
	if err != nil {
		return err
	}
	if g.OrgID != tc.OrgID {
		// SECURITY: without RLS in force, a fresh row naming another org would otherwise land in it.
		return &NotFoundError{}
	}
	t := s.grants
	refresh, access := nullableBytea(g.RefreshSealed), nullableBytea(g.AccessSealed)
	expires := entity.NullTimestampz()
	if g.AccessExpiresAt != nil {
		expires = postgres.TimestampzT(g.AccessExpiresAt.UTC())
	}
	lastError := entity.NullText()
	if g.LastError != "" {
		lastError = postgres.String(string(g.LastError))
	}
	scopes := strings.Join(g.Scopes, " ")
	stmt := t.INSERT(t.AllColumns).
		VALUES(
			g.ID, g.OrgID, g.ProjectID, string(g.Target.Kind), g.Target.ID, g.Issuer, g.Resource, g.ClientID, scopes, g.Permission,
			g.Subject, g.Email, refresh, access, expires, string(g.Status), lastError, g.ConnectedBy, g.CreatedAt.UTC(), g.UpdatedAt.UTC(),
		).
		ON_CONFLICT(t.TargetKind, t.TargetID).
		// SECURITY: the conflict clause is guarded by org, or an upsert on another tenant's target would rewrite that row.
		DO_UPDATE(
			postgres.SET(
				t.Issuer.SET(postgres.String(g.Issuer)),
				t.Resource.SET(postgres.String(g.Resource)),
				t.ClientID.SET(postgres.String(g.ClientID)),
				t.Scopes.SET(postgres.String(scopes)),
				t.Permission.SET(postgres.String(g.Permission)),
				t.Subject.SET(postgres.String(g.Subject)),
				t.Email.SET(postgres.String(g.Email)),
				t.RefreshSealed.SET(refresh),
				t.AccessSealed.SET(access),
				t.AccessExpiresAt.SET(expires),
				t.Status.SET(postgres.String(string(g.Status))),
				t.LastError.SET(lastError),
				t.ConnectedBy.SET(postgres.UUID(g.ConnectedBy)),
				t.CreatedAt.SET(postgres.TimestampzT(g.CreatedAt.UTC())),
				t.UpdatedAt.SET(postgres.TimestampzT(g.UpdatedAt.UTC())),
			).WHERE(t.OrgID.EQ(postgres.UUID(tc.OrgID))),
		)
	var res sql.Result
	err = db.Write(ctx, s.pool, func(q qrm.DB) (err error) {
		res, err = stmt.ExecContext(ctx, q)
		return err
	})
	if err != nil {
		if db.IsRowSecurityViolation(err) {
			return &NotFoundError{}
		}
		return fmt.Errorf("oauthgrant.postgres: Save: %w", err)
	}
	// NOTE: zero rows means the conflict clause's org guard refused.
	if n, rowsErr := res.RowsAffected(); rowsErr == nil && n == 0 {
		return &NotFoundError{}
	}
	return nil
}

func nullableBytea(b []byte) postgres.ByteaExpression {
	if len(b) == 0 {
		return entity.NullBytea()
	}
	return postgres.Bytea(b)
}

// Delete removes the grant id of the org on ctx.
func (s *postgresStore) Delete(ctx context.Context, id uuid.UUID) error {
	tc, err := tenant.From(ctx)
	if err != nil {
		return err
	}
	t := s.grants
	stmt := t.DELETE().WHERE(t.ID.EQ(postgres.UUID(id)).AND(t.OrgID.EQ(postgres.UUID(tc.OrgID))))
	err = db.Write(ctx, s.pool, func(q qrm.DB) error {
		_, execErr := stmt.ExecContext(ctx, q)
		return execErr
	})
	if err != nil {
		return fmt.Errorf("oauthgrant.postgres: Delete: %w", err)
	}
	return nil
}
