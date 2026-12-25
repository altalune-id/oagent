package widget

import (
	"encoding/json"
	"fmt"
	"strings"
	"time"

	"github.com/go-jet/jet/v2/postgres"
	"github.com/google/uuid"

	"altalune.id/oagent/internal/kernel/db"
	"altalune.id/oagent/schema/entity"
)

type postgresStore struct {
	pool    db.Pool
	widgets *entity.Widgets
	revoked *entity.WidgetRevokedVisitors
	origins postgres.Expression
	resolve string
	usage   string
}

// NewStore builds the Postgres store over pool.
func NewStore(pool db.Pool, schema, tablePrefix string) *postgresStore {
	if schema == "" {
		schema = "public"
	}
	return &postgresStore{
		pool:    pool,
		widgets: entity.NewWidgets(schema, tablePrefix),
		revoked: entity.NewWidgetRevokedVisitors(schema, tablePrefix),
		origins: postgres.Raw("array_to_string(widgets.allowed_origins, ',')"),
		// NOTE: RawStatement because go-jet has no builder for a set-returning function in FROM position.
		resolve: `SELECT x.id AS "widgets.id", x.org_id AS "widgets.org_id", ` +
			`x.project_id AS "widgets.project_id", x.agent_id AS "widgets.agent_id" FROM ` +
			schema + "." + tablePrefix + "resolve_widget_by_public_id(#publicID) x",
		// NOTE: RawStatement because the day must come from the database clock, with a row even when nothing is counted.
		usage: `SELECT d.day AS "usage.day", COALESCE((SELECT u.runs FROM ` + schema + "." + tablePrefix +
			`widget_daily_runs u WHERE u.widget_id = #widgetID AND u.org_id = #orgID AND u.day = d.day), 0) AS "usage.runs" ` +
			`FROM (SELECT (now() AT TIME ZONE 'UTC')::date AS day) d`,
	}
}

// SECURITY: an origin is checked before it reaches the store, so it holds no quote, comma, brace or backslash.
func originsExpr(origins []string) postgres.StringExpression {
	return postgres.StringExp(postgres.CAST(postgres.String("{" + strings.Join(origins, ",") + "}")).AS("text[]"))
}

func splitOrigins(s string) []string {
	if s == "" {
		return nil
	}
	return strings.Split(s, ",")
}

type widgetRow struct {
	ID             uuid.UUID `alias:"widgets.id"`
	PublicID       string    `alias:"widgets.public_id"`
	OrgID          uuid.UUID `alias:"widgets.org_id"`
	ProjectID      uuid.UUID `alias:"widgets.project_id"`
	AgentID        uuid.UUID `alias:"widgets.agent_id"`
	Name           string    `alias:"widgets.name"`
	Enabled        bool      `alias:"widgets.enabled"`
	AllowAnonymous bool      `alias:"widgets.allow_anonymous"`
	AllowSigned    bool      `alias:"widgets.allow_signed"`
	DirectLink     bool      `alias:"widgets.direct_link"`
	AllowedOrigins string    `alias:"widgets.allowed_origins"`
	DailyRunCap    *int32    `alias:"widgets.daily_run_cap"`
	Config         string    `alias:"widgets.config"`
	TokenEpoch     int32     `alias:"widgets.token_epoch"`
	CreatedAt      time.Time `alias:"widgets.created_at"`
	UpdatedAt      time.Time `alias:"widgets.updated_at"`
}

func (r *widgetRow) toWidget() (*Widget, error) {
	w := &Widget{
		ID: r.ID, PublicID: r.PublicID, OrgID: r.OrgID, ProjectID: r.ProjectID, AgentID: r.AgentID,
		Settings: Settings{
			Name: r.Name, Enabled: r.Enabled, AllowAnonymous: r.AllowAnonymous, AllowSigned: r.AllowSigned,
			DirectLink: r.DirectLink, AllowedOrigins: splitOrigins(r.AllowedOrigins), DailyRunCap: r.DailyRunCap,
		},
		TokenEpoch: r.TokenEpoch, CreatedAt: r.CreatedAt.UTC(), UpdatedAt: r.UpdatedAt.UTC(),
	}
	if err := json.Unmarshal([]byte(r.Config), &w.Config); err != nil {
		return nil, fmt.Errorf("config: %w", err)
	}
	return w, nil
}
