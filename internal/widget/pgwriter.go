package widget

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/go-jet/jet/v2/postgres"
	"github.com/go-jet/jet/v2/qrm"
	"github.com/google/uuid"

	"altalune.id/oagent/internal/kernel/db"
	"altalune.id/oagent/internal/kernel/tenant"
)

var errLockOutsideTx = errors.New("widget.postgres: a row lock needs a transaction")

// LockForUpdate loads a widget FOR UPDATE, so another write to it waits for the unit of work on ctx.
func (s *postgresStore) LockForUpdate(ctx context.Context, id uuid.UUID) (*Widget, error) {
	tc, err := tenant.From(ctx)
	if err != nil {
		return nil, err
	}
	tx, ok := db.CurrentTx(ctx)
	if !ok {
		return nil, errLockOutsideTx
	}
	stmt := s.selectWidget(s.widgets.ID.EQ(postgres.UUID(id)).AND(s.widgets.OrgID.EQ(postgres.UUID(tc.OrgID)))).FOR(postgres.UPDATE())
	w, err := scanWidget(ctx, tx, stmt)
	if err != nil && !IsNotFoundError(err) {
		return nil, fmt.Errorf("widget.postgres: LockForUpdate: %w", err)
	}
	return w, err
}

// Insert adds a widget of the org on ctx; an agent that has one already is an *AlreadyExistsError.
func (s *postgresStore) Insert(ctx context.Context, w *Widget) error {
	tc, err := tenant.From(ctx)
	if err != nil {
		return err
	}
	if w.OrgID != tc.OrgID {
		// SECURITY: without RLS in force, a fresh row naming another org would otherwise land in it.
		return &NotFoundError{}
	}
	config, err := json.Marshal(w.Config)
	if err != nil {
		return fmt.Errorf("widget.postgres: Insert: %w", err)
	}
	t := s.widgets
	stmt := t.INSERT(t.AllColumns).VALUES(
		w.ID, w.PublicID, w.OrgID, w.ProjectID, w.AgentID, w.Name, w.Enabled, w.AllowAnonymous, w.AllowSigned, w.DirectLink,
		originsExpr(w.AllowedOrigins), w.DailyRunCap, string(config), w.TokenEpoch, w.CreatedAt.UTC(), w.UpdatedAt.UTC(),
	)
	err = db.Write(ctx, s.pool, func(q qrm.DB) error {
		_, err := stmt.ExecContext(ctx, q)
		return err
	})
	if err != nil {
		if name, ok := db.ViolatedConstraint(err); ok && db.IsUniqueViolation(err) && strings.HasSuffix(name, "widgets_agent_key") {
			return &AlreadyExistsError{}
		}
		// NOTE: the agent can be deleted between the reach check and the insert.
		if db.IsForeignKeyViolation(err) || db.IsRowSecurityViolation(err) {
			return &NotFoundError{}
		}
		return fmt.Errorf("widget.postgres: Insert: %w", err)
	}
	return nil
}

// Update writes a widget's settings, never its token epoch.
func (s *postgresStore) Update(ctx context.Context, w *Widget) error {
	tc, err := tenant.From(ctx)
	if err != nil {
		return err
	}
	config, err := json.Marshal(w.Config)
	if err != nil {
		return fmt.Errorf("widget.postgres: Update: %w", err)
	}
	t := s.widgets
	dailyCap := postgres.IntExp(postgres.NULL)
	if w.DailyRunCap != nil {
		dailyCap = postgres.Int32(*w.DailyRunCap)
	}
	stmt := t.UPDATE().SET(
		t.Name.SET(postgres.String(w.Name)),
		t.Enabled.SET(postgres.Bool(w.Enabled)),
		t.AllowAnonymous.SET(postgres.Bool(w.AllowAnonymous)),
		t.AllowSigned.SET(postgres.Bool(w.AllowSigned)),
		t.DirectLink.SET(postgres.Bool(w.DirectLink)),
		t.AllowedOrigins.SET(originsExpr(w.AllowedOrigins)),
		t.DailyRunCap.SET(dailyCap),
		t.Config.SET(postgres.StringExp(postgres.CAST(postgres.String(string(config))).AS("jsonb"))),
		t.UpdatedAt.SET(postgres.TimestampzT(w.UpdatedAt.UTC())),
	).WHERE(t.ID.EQ(postgres.UUID(w.ID)).AND(t.OrgID.EQ(postgres.UUID(tc.OrgID))))
	return s.exec(ctx, "Update", stmt)
}

// Delete removes a widget of the org on ctx by id.
func (s *postgresStore) Delete(ctx context.Context, id uuid.UUID) error {
	tc, err := tenant.From(ctx)
	if err != nil {
		return err
	}
	t := s.widgets
	return s.exec(ctx, "Delete", t.DELETE().WHERE(t.ID.EQ(postgres.UUID(id)).AND(t.OrgID.EQ(postgres.UUID(tc.OrgID)))))
}

func (s *postgresStore) exec(ctx context.Context, verb string, stmt postgres.Statement) error {
	var res sql.Result
	err := db.Write(ctx, s.pool, func(q qrm.DB) (err error) {
		res, err = stmt.ExecContext(ctx, q)
		return err
	})
	if err != nil {
		return fmt.Errorf("widget.postgres: %s: %w", verb, err)
	}
	if n, rowsErr := res.RowsAffected(); rowsErr == nil && n == 0 {
		return &NotFoundError{}
	}
	return nil
}

// BumpEpoch raises a widget's token epoch by one in one statement, so concurrent bumps each count.
func (s *postgresStore) BumpEpoch(ctx context.Context, id uuid.UUID, now time.Time) (*Widget, error) {
	tc, err := tenant.From(ctx)
	if err != nil {
		return nil, err
	}
	t := s.widgets
	cols := s.columns()
	stmt := t.UPDATE().SET(
		t.TokenEpoch.SET(t.TokenEpoch.ADD(postgres.Int32(1))),
		t.UpdatedAt.SET(postgres.TimestampzT(now.UTC())),
	).WHERE(t.ID.EQ(postgres.UUID(id)).AND(t.OrgID.EQ(postgres.UUID(tc.OrgID)))).
		RETURNING(cols...)
	var w *Widget
	err = db.Write(ctx, s.pool, func(q qrm.DB) (err error) {
		w, err = scanWidget(ctx, q, stmt)
		return err
	})
	if err != nil {
		if IsNotFoundError(err) {
			return nil, err
		}
		return nil, fmt.Errorf("widget.postgres: BumpEpoch: %w", err)
	}
	return w, nil
}

// Revoke records a logged-out visitor of a widget of the org on ctx.
func (s *postgresStore) Revoke(ctx context.Context, w *Widget, visitorHash string, now time.Time) error {
	tc, err := tenant.From(ctx)
	if err != nil {
		return err
	}
	if w.OrgID != tc.OrgID {
		return &NotFoundError{}
	}
	t := s.revoked
	stmt := t.INSERT(t.OrgID, t.ProjectID, t.WidgetID, t.VisitorHash, t.RevokedAt).
		VALUES(w.OrgID, w.ProjectID, w.ID, visitorHash, now.UTC()).
		ON_CONFLICT(t.WidgetID, t.VisitorHash).DO_NOTHING()
	err = db.Write(ctx, s.pool, func(q qrm.DB) error {
		_, err := stmt.ExecContext(ctx, q)
		return err
	})
	if err != nil {
		// NOTE: the widget can be deleted between the read and the insert.
		if db.IsForeignKeyViolation(err) {
			return &NotFoundError{}
		}
		return fmt.Errorf("widget.postgres: Revoke: %w", err)
	}
	return nil
}
