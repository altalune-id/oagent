package limits

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"time"

	"github.com/go-jet/jet/v2/postgres"
	"github.com/go-jet/jet/v2/qrm"
	"github.com/google/uuid"

	"altalune.id/oagent/internal/kernel/db"
	"altalune.id/oagent/schema/entity"
)

type postgresStore struct {
	pool      db.Pool
	prefix    string
	plans     *entity.PlanLimits
	overrides *entity.LimitOverrides
}

// NewStore builds the Postgres store over pool.
func NewStore(pool db.Pool, schema, tablePrefix string) Store {
	if schema == "" {
		schema = "public"
	}
	return &postgresStore{
		pool:      pool,
		prefix:    schema + "." + tablePrefix,
		plans:     entity.NewPlanLimits(schema, tablePrefix),
		overrides: entity.NewLimitOverrides(schema, tablePrefix),
	}
}

func (s *postgresStore) table(kind SubjectKind) string {
	switch kind {
	case SubjectUser:
		return s.prefix + "users"
	case SubjectOrg:
		return s.prefix + "orgs"
	default:
		return s.prefix + "projects"
	}
}

// NOTE: an org row hidden by RLS resolves to the default plan, so a check outside the org's scope never reads another plan.
func (s *postgresStore) Resolve(ctx context.Context, key Key, sub Subject) (value int64, ok bool, err error) {
	plan := "$4"
	if sub.Kind == SubjectOrg {
		plan = "COALESCE((SELECT o.plan FROM " + s.prefix + "orgs o WHERE o.id = $2), $4)"
	}
	q := "SELECT value FROM (" +
		"SELECT value, 0 AS pri FROM " + s.prefix + "limit_overrides WHERE subject_kind = $1 AND subject_id = $2 AND key = $3 " +
		"UNION ALL SELECT value, 1 FROM " + s.prefix + "plan_limits WHERE key = $3 AND plan = " + plan +
		") r ORDER BY pri LIMIT 1"
	var v sql.NullInt64
	err = db.Read(ctx, s.pool, func(q2 qrm.DB) error {
		rows, err := q2.QueryContext(ctx, q, string(sub.Kind), sub.ID, string(key), DefaultPlan)
		if err != nil {
			return err
		}
		if ok = rows.Next(); ok {
			if err := rows.Scan(&v); err != nil {
				return errors.Join(err, rows.Close())
			}
		}
		return errors.Join(rows.Err(), rows.Close())
	})
	if err != nil {
		return 0, false, fmt.Errorf("limits.postgres: resolve: %w", err)
	}
	return nullToLimit(v), ok, nil
}

func (s *postgresStore) Lock(ctx context.Context, subs []Subject) error {
	tx, ok := db.CurrentTx(ctx)
	if !ok {
		return &NoUnitOfWorkError{}
	}
	for _, sub := range subs {
		q := "SELECT 1 FROM " + s.table(sub.Kind) + " WHERE id = $1 FOR NO KEY UPDATE" //nolint:gosec // G202: schema, prefix, fixed name.
		rows, err := tx.QueryContext(ctx, q, sub.ID)
		if err != nil {
			return fmt.Errorf("limits.postgres: lock %s: %w", sub.Kind, err)
		}
		locked := rows.Next()
		if err := errors.Join(rows.Err(), rows.Close()); err != nil {
			return fmt.Errorf("limits.postgres: lock %s: %w", sub.Kind, err)
		}
		if !locked {
			return fmt.Errorf("limits.postgres: lock %s %s: no row", sub.Kind, sub.ID)
		}
	}
	return nil
}

func value(v int64) postgres.IntegerExpression {
	if v == Unlimited {
		return entity.NullInteger()
	}
	return postgres.Int64(v)
}

func by(id uuid.UUID) postgres.Expression {
	if id == uuid.Nil {
		return entity.NullUUID()
	}
	return postgres.UUID(id)
}

func (s *postgresStore) exec(ctx context.Context, op string, stmt postgres.Statement) error {
	if err := db.Write(ctx, s.pool, func(q qrm.DB) error { _, err := stmt.ExecContext(ctx, q); return err }); err != nil {
		return fmt.Errorf("limits.postgres: %s: %w", op, err)
	}
	return nil
}

func (s *postgresStore) SetPlan(ctx context.Context, plan string, key Key, v int64, updatedBy uuid.UUID) error {
	now := time.Now().UTC()
	stmt := s.plans.INSERT(s.plans.AllColumns).
		VALUES(plan, string(key), value(v), now, by(updatedBy)).
		ON_CONFLICT(s.plans.Plan, s.plans.Key).
		DO_UPDATE(postgres.SET(
			s.plans.Value.SET(value(v)),
			s.plans.UpdatedAt.SET(postgres.TimestampzT(now)),
			s.plans.UpdatedBy.SET(postgres.StringExp(by(updatedBy))),
		))
	return s.exec(ctx, "set plan", stmt)
}

func (s *postgresStore) ClearPlan(ctx context.Context, plan string, key Key) error {
	stmt := s.plans.DELETE().WHERE(s.plans.Plan.EQ(postgres.String(plan)).AND(s.plans.Key.EQ(postgres.String(string(key)))))
	return s.exec(ctx, "clear plan", stmt)
}

func (s *postgresStore) SetOverride(ctx context.Context, sub Subject, key Key, v int64, updatedBy uuid.UUID) error {
	now := time.Now().UTC()
	stmt := s.overrides.INSERT(s.overrides.AllColumns).
		VALUES(string(sub.Kind), postgres.UUID(sub.ID), string(key), value(v), now, by(updatedBy)).
		ON_CONFLICT(s.overrides.SubjectKind, s.overrides.SubjectID, s.overrides.Key).
		DO_UPDATE(postgres.SET(
			s.overrides.Value.SET(value(v)),
			s.overrides.UpdatedAt.SET(postgres.TimestampzT(now)),
			s.overrides.UpdatedBy.SET(postgres.StringExp(by(updatedBy))),
		))
	return s.exec(ctx, "set override", stmt)
}

func (s *postgresStore) ClearOverride(ctx context.Context, sub Subject, key Key) error {
	stmt := s.overrides.DELETE().WHERE(
		s.overrides.SubjectKind.EQ(postgres.String(string(sub.Kind))).
			AND(s.overrides.SubjectID.EQ(postgres.UUID(sub.ID))).
			AND(s.overrides.Key.EQ(postgres.String(string(key)))))
	return s.exec(ctx, "clear override", stmt)
}

type planRow struct {
	Plan  string        `alias:"plan_limits.plan"`
	Key   string        `alias:"plan_limits.key"`
	Value sql.NullInt64 `alias:"plan_limits.value"`
}

func (s *postgresStore) ListPlan(ctx context.Context, plan string) ([]PlanEntry, error) {
	stmt := postgres.SELECT(s.plans.Plan, s.plans.Key, s.plans.Value).FROM(s.plans).
		WHERE(s.plans.Plan.EQ(postgres.String(plan))).ORDER_BY(s.plans.Key.ASC())
	var rows []planRow
	if err := db.Read(ctx, s.pool, func(q qrm.DB) error { return stmt.QueryContext(ctx, q, &rows) }); err != nil && !db.IsNoRows(err) {
		return nil, fmt.Errorf("limits.postgres: list plan: %w", err)
	}
	out := make([]PlanEntry, 0, len(rows))
	for _, r := range rows {
		out = append(out, PlanEntry{Plan: r.Plan, Key: Key(r.Key), Value: nullToLimit(r.Value)})
	}
	return out, nil
}

type overrideRow struct {
	SubjectKind string        `alias:"limit_overrides.subject_kind"`
	SubjectID   uuid.UUID     `alias:"limit_overrides.subject_id"`
	Key         string        `alias:"limit_overrides.key"`
	Value       sql.NullInt64 `alias:"limit_overrides.value"`
}

func (s *postgresStore) ListOverrides(ctx context.Context) ([]Override, error) {
	stmt := postgres.SELECT(s.overrides.SubjectKind, s.overrides.SubjectID, s.overrides.Key, s.overrides.Value).FROM(s.overrides).
		ORDER_BY(s.overrides.SubjectKind.ASC(), s.overrides.SubjectID.ASC(), s.overrides.Key.ASC())
	var rows []overrideRow
	if err := db.Read(ctx, s.pool, func(q qrm.DB) error { return stmt.QueryContext(ctx, q, &rows) }); err != nil && !db.IsNoRows(err) {
		return nil, fmt.Errorf("limits.postgres: list overrides: %w", err)
	}
	out := make([]Override, 0, len(rows))
	for _, r := range rows {
		sub := Subject{Kind: SubjectKind(r.SubjectKind), ID: r.SubjectID}
		out = append(out, Override{Subject: sub, Key: Key(r.Key), Value: nullToLimit(r.Value)})
	}
	return out, nil
}

func nullToLimit(v sql.NullInt64) int64 {
	if !v.Valid {
		return Unlimited
	}
	return v.Int64
}
