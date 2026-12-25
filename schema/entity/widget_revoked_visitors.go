package entity

import "github.com/go-jet/jet/v2/postgres"

// WidgetRevokedVisitors is the jet binding for the widget_revoked_visitors table.
type WidgetRevokedVisitors struct {
	postgres.Table

	OrgID       postgres.ColumnString
	ProjectID   postgres.ColumnString
	WidgetID    postgres.ColumnString
	VisitorHash postgres.ColumnString
	RevokedAt   postgres.ColumnTimestampz

	AllColumns postgres.ColumnList
}

// NewWidgetRevokedVisitors builds the widget_revoked_visitors binding.
func NewWidgetRevokedVisitors(schema, tablePrefix string) *WidgetRevokedVisitors {
	if schema == "" {
		schema = "public"
	}
	var (
		orgID       = postgres.StringColumn("org_id")
		projectID   = postgres.StringColumn("project_id")
		widgetID    = postgres.StringColumn("widget_id")
		visitorHash = postgres.StringColumn("visitor_hash")
		revokedAt   = postgres.TimestampzColumn("revoked_at")
		all         = postgres.ColumnList{orgID, projectID, widgetID, visitorHash, revokedAt}
	)
	return &WidgetRevokedVisitors{
		Table:       postgres.NewTable(schema, tablePrefix+"widget_revoked_visitors", "widget_revoked_visitors", all...),
		OrgID:       orgID,
		ProjectID:   projectID,
		WidgetID:    widgetID,
		VisitorHash: visitorHash,
		RevokedAt:   revokedAt,
		AllColumns:  all,
	}
}
