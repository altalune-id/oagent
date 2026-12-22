package oauthgrant

import (
	"context"
	"database/sql"
	"errors"
	"fmt"

	"github.com/go-jet/jet/v2/postgres"
	"github.com/go-jet/jet/v2/qrm"
	"github.com/google/uuid"

	"altalune.id/oagent/internal/kernel/db"
	"altalune.id/oagent/internal/kernel/tenant"
)

var errLockOutsideTx = errors.New("oauthgrant.postgres: a row lock needs a transaction")

// ResolvePending names the pending row of stateHash and its org through a definer, so the callback can scope before it reads the row.
func (s *postgresStore) ResolvePending(ctx context.Context, stateHash []byte) (id, orgID uuid.UUID, returnPath string, err error) {
	var row struct {
		ID         uuid.UUID `alias:"oauth_pending.id"`
		OrgID      uuid.UUID `alias:"oauth_pending.org_id"`
		ReturnPath string    `alias:"oauth_pending.return_path"`
	}
	stmt := postgres.RawStatement(s.resolve, postgres.RawArgs{"#stateHash": stateHash})
	if err := db.ReadPrimary(ctx, s.pool, func(q qrm.DB) error { return stmt.QueryContext(ctx, q, &row) }); err != nil {
		if db.IsNoRows(err) {
			return uuid.Nil, uuid.Nil, "", &NotFoundError{}
		}
		return uuid.Nil, uuid.Nil, "", fmt.Errorf("oauthgrant.postgres: ResolvePending: %w", err)
	}
	return row.ID, row.OrgID, row.ReturnPath, nil
}

// ByTarget loads the grant of t in the org on ctx.
func (s *postgresStore) ByTarget(ctx context.Context, t Target) (*Grant, error) {
	stmt, err := s.byTargetStmt(ctx, t)
	if err != nil {
		return nil, err
	}
	var row grantRow
	if err := db.ReadPrimary(ctx, s.pool, func(q qrm.DB) error { return stmt.QueryContext(ctx, q, &row) }); err != nil {
		if db.IsNoRows(err) {
			return nil, &NotFoundError{}
		}
		return nil, fmt.Errorf("oauthgrant.postgres: ByTarget: %w", err)
	}
	return row.toGrant(), nil
}

func (s *postgresStore) byTargetStmt(ctx context.Context, t Target) (postgres.SelectStatement, error) {
	tc, err := tenant.From(ctx)
	if err != nil {
		return nil, err
	}
	g := s.grants
	return postgres.SELECT(g.AllColumns).
		FROM(g).
		WHERE(g.TargetKind.EQ(postgres.String(string(t.Kind))).
			AND(g.TargetID.EQ(postgres.UUID(t.ID))).
			AND(g.OrgID.EQ(postgres.UUID(tc.OrgID)))).
		LIMIT(1), nil
}

// LockByTarget loads the grant of t FOR UPDATE under a lock timeout; an absent grant is nil, nil.
func (s *postgresStore) LockByTarget(ctx context.Context, t Target) (*Grant, error) {
	tx, err := s.lockTx(ctx)
	if err != nil {
		return nil, err
	}
	sel, err := s.byTargetStmt(ctx, t)
	if err != nil {
		return nil, err
	}
	var row grantRow
	if err := sel.FOR(postgres.UPDATE()).QueryContext(ctx, tx, &row); err != nil {
		if db.IsNoRows(err) {
			return nil, nil
		}
		return nil, fmt.Errorf("oauthgrant.postgres: LockByTarget: %w", err)
	}
	return row.toGrant(), nil
}

// LockConnected loads the org's grants in status ok, those of userID alone unless it is uuid.Nil, FOR UPDATE under a lock timeout.
func (s *postgresStore) LockConnected(ctx context.Context, orgID, userID uuid.UUID) ([]*Grant, error) {
	tx, err := s.lockTx(ctx)
	if err != nil {
		return nil, err
	}
	g := s.grants
	cond := g.OrgID.EQ(postgres.UUID(orgID)).AND(g.Status.EQ(postgres.String(string(StatusOK))))
	if userID != uuid.Nil {
		cond = cond.AND(g.ConnectedBy.EQ(postgres.UUID(userID)))
	}
	stmt := postgres.SELECT(g.AllColumns).FROM(g).WHERE(cond).ORDER_BY(g.ID.ASC()).FOR(postgres.UPDATE())
	var rows []grantRow
	if err := stmt.QueryContext(ctx, tx, &rows); err != nil {
		return nil, fmt.Errorf("oauthgrant.postgres: LockConnected: %w", err)
	}
	out := make([]*Grant, 0, len(rows))
	for i := range rows {
		out = append(out, rows[i].toGrant())
	}
	return out, nil
}

func (s *postgresStore) lockTx(ctx context.Context) (*sql.Tx, error) {
	if _, err := tenant.From(ctx); err != nil {
		return nil, err
	}
	tx, ok := db.CurrentTx(ctx)
	if !ok {
		return nil, errLockOutsideTx
	}
	if err := db.SetLockTimeoutInTx(ctx, LockTimeout); err != nil {
		return nil, fmt.Errorf("oauthgrant.postgres: %w", err)
	}
	return tx, nil
}
