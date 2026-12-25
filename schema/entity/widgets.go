package entity

import "github.com/go-jet/jet/v2/postgres"

// Widgets is the jet binding for the widgets table.
type Widgets struct {
	postgres.Table

	ID             postgres.ColumnString
	PublicID       postgres.ColumnString
	OrgID          postgres.ColumnString
	ProjectID      postgres.ColumnString
	AgentID        postgres.ColumnString
	Name           postgres.ColumnString
	Enabled        postgres.ColumnBool
	AllowAnonymous postgres.ColumnBool
	AllowSigned    postgres.ColumnBool
	DirectLink     postgres.ColumnBool
	AllowedOrigins postgres.ColumnString
	DailyRunCap    postgres.ColumnInteger
	Config         postgres.ColumnString
	TokenEpoch     postgres.ColumnInteger
	CreatedAt      postgres.ColumnTimestampz
	UpdatedAt      postgres.ColumnTimestampz

	AllColumns postgres.ColumnList
}

// NewWidgets builds the widgets binding.
func NewWidgets(schema, tablePrefix string) *Widgets {
	if schema == "" {
		schema = "public"
	}
	var (
		id             = postgres.StringColumn("id")
		publicID       = postgres.StringColumn("public_id")
		orgID          = postgres.StringColumn("org_id")
		projectID      = postgres.StringColumn("project_id")
		agentID        = postgres.StringColumn("agent_id")
		name           = postgres.StringColumn("name")
		enabled        = postgres.BoolColumn("enabled")
		allowAnonymous = postgres.BoolColumn("allow_anonymous")
		allowSigned    = postgres.BoolColumn("allow_signed")
		directLink     = postgres.BoolColumn("direct_link")
		allowedOrigins = postgres.StringColumn("allowed_origins")
		dailyRunCap    = postgres.IntegerColumn("daily_run_cap")
		config         = postgres.StringColumn("config")
		tokenEpoch     = postgres.IntegerColumn("token_epoch")
		createdAt      = postgres.TimestampzColumn("created_at")
		updatedAt      = postgres.TimestampzColumn("updated_at")
		all            = postgres.ColumnList{
			id, publicID, orgID, projectID, agentID, name, enabled, allowAnonymous, allowSigned, directLink, allowedOrigins,
			dailyRunCap, config, tokenEpoch, createdAt, updatedAt,
		}
	)
	return &Widgets{
		Table:          postgres.NewTable(schema, tablePrefix+"widgets", "widgets", all...),
		ID:             id,
		PublicID:       publicID,
		OrgID:          orgID,
		ProjectID:      projectID,
		AgentID:        agentID,
		Name:           name,
		Enabled:        enabled,
		AllowAnonymous: allowAnonymous,
		AllowSigned:    allowSigned,
		DirectLink:     directLink,
		AllowedOrigins: allowedOrigins,
		DailyRunCap:    dailyRunCap,
		Config:         config,
		TokenEpoch:     tokenEpoch,
		CreatedAt:      createdAt,
		UpdatedAt:      updatedAt,
		AllColumns:     all,
	}
}
