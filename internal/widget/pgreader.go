package widget

import (
	"context"
	"fmt"
	"time"

	"github.com/go-jet/jet/v2/postgres"
	"github.com/go-jet/jet/v2/qrm"
	"github.com/google/uuid"

	"altalune.id/oagent/internal/kernel/db"
	"altalune.id/oagent/internal/kernel/tenant"
)

func (s *postgresStore) columns() []postgres.Projection {
	t := s.widgets
	return []postgres.Projection{
		t.ID, t.PublicID, t.OrgID, t.ProjectID, t.AgentID, t.Name, t.Enabled, t.AllowAnonymous, t.AllowSigned, t.DirectLink,
		s.origins.AS("widgets.allowed_origins"), t.DailyRunCap, t.Config, t.TokenEpoch, t.CreatedAt, t.UpdatedAt,
	}
}

func (s *postgresStore) selectWidget(where postgres.BoolExpression) postgres.SelectStatement {
	cols := s.columns()
	return postgres.SELECT(cols[0], cols[1:]...).FROM(s.widgets).WHERE(where).LIMIT(1)
}

func scanWidget(ctx context.Context, q qrm.DB, stmt postgres.Statement) (*Widget, error) {
	var row widgetRow
	if err := stmt.QueryContext(ctx, q, &row); err != nil {
		if db.IsNoRows(err) {
			return nil, &NotFoundError{}
		}
		return nil, err
	}
	return row.toWidget()
}

// SECURITY: the session token epoch is read from the primary, so ended sessions never come back from a replica.
func (s *postgresStore) byColumn(ctx context.Context, verb string, column postgres.ColumnString, id uuid.UUID) (*Widget, error) {
	tc, err := tenant.From(ctx)
	if err != nil {
		return nil, err
	}
	stmt := s.selectWidget(column.EQ(postgres.UUID(id)).AND(s.widgets.OrgID.EQ(postgres.UUID(tc.OrgID))))
	var w *Widget
	err = db.ReadPrimary(ctx, s.pool, func(q qrm.DB) (err error) {
		w, err = scanWidget(ctx, q, stmt)
		return err
	})
	if err != nil {
		if IsNotFoundError(err) {
			return nil, err
		}
		return nil, fmt.Errorf("widget.postgres: %s: %w", verb, err)
	}
	return w, nil
}

// ByID loads a widget of the org on ctx by id.
func (s *postgresStore) ByID(ctx context.Context, id uuid.UUID) (*Widget, error) {
	return s.byColumn(ctx, "ByID", s.widgets.ID, id)
}

// ByAgent loads the widget of an agent of the org on ctx.
func (s *postgresStore) ByAgent(ctx context.Context, agentID uuid.UUID) (*Widget, error) {
	return s.byColumn(ctx, "ByAgent", s.widgets.AgentID, agentID)
}

// Resolve names publicID's widget, agent and org through a definer, so a caller with no active org can check reach and then scope.
func (s *postgresStore) Resolve(ctx context.Context, publicID string) (Ref, error) {
	var row struct {
		ID        uuid.UUID `alias:"widgets.id"`
		OrgID     uuid.UUID `alias:"widgets.org_id"`
		ProjectID uuid.UUID `alias:"widgets.project_id"`
		AgentID   uuid.UUID `alias:"widgets.agent_id"`
	}
	stmt := postgres.RawStatement(s.resolve, postgres.RawArgs{"#publicID": publicID})
	if err := db.Read(ctx, s.pool, func(q qrm.DB) error { return stmt.QueryContext(ctx, q, &row) }); err != nil {
		if db.IsNoRows(err) {
			return Ref{}, &NotFoundError{}
		}
		return Ref{}, fmt.Errorf("widget.postgres: Resolve: %w", err)
	}
	return Ref(row), nil
}

// Usage returns the database's current UTC day and the runs counted for the widget on it.
func (s *postgresStore) Usage(ctx context.Context, id uuid.UUID) (time.Time, int32, error) {
	tc, err := tenant.From(ctx)
	if err != nil {
		return time.Time{}, 0, err
	}
	var row struct {
		Day  time.Time `alias:"usage.day"`
		Runs int32     `alias:"usage.runs"`
	}
	stmt := postgres.RawStatement(s.usage, postgres.RawArgs{"#widgetID": id.String(), "#orgID": tc.OrgID.String()})
	if err := db.Read(ctx, s.pool, func(q qrm.DB) error { return stmt.QueryContext(ctx, q, &row) }); err != nil {
		return time.Time{}, 0, fmt.Errorf("widget.postgres: Usage: %w", err)
	}
	return row.Day.UTC(), row.Runs, nil
}

// Revoked reports whether a visitor of the org on ctx logged out of the widget.
func (s *postgresStore) Revoked(ctx context.Context, widgetID uuid.UUID, visitorHash string) (bool, error) {
	tc, err := tenant.From(ctx)
	if err != nil {
		return false, err
	}
	t := s.revoked
	stmt := postgres.SELECT(t.VisitorHash).FROM(t).WHERE(
		t.WidgetID.EQ(postgres.UUID(widgetID)).AND(t.VisitorHash.EQ(postgres.String(visitorHash))).
			AND(t.OrgID.EQ(postgres.UUID(tc.OrgID)))).LIMIT(1)
	var row struct {
		Hash string `alias:"widget_revoked_visitors.visitor_hash"`
	}
	err = db.ReadPrimary(ctx, s.pool, func(q qrm.DB) error { return stmt.QueryContext(ctx, q, &row) })
	switch {
	case db.IsNoRows(err):
		return false, nil
	case err != nil:
		return false, fmt.Errorf("widget.postgres: Revoked: %w", err)
	}
	return true, nil
}
