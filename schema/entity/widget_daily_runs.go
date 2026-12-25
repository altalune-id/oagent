package entity

import "github.com/go-jet/jet/v2/postgres"

// WidgetDailyRuns is the jet binding for the widget_daily_runs table.
type WidgetDailyRuns struct {
	postgres.Table

	OrgID     postgres.ColumnString
	ProjectID postgres.ColumnString
	WidgetID  postgres.ColumnString
	Day       postgres.ColumnDate
	Runs      postgres.ColumnInteger

	AllColumns postgres.ColumnList
}

// NewWidgetDailyRuns builds the widget_daily_runs binding.
func NewWidgetDailyRuns(schema, tablePrefix string) *WidgetDailyRuns {
	if schema == "" {
		schema = "public"
	}
	var (
		orgID     = postgres.StringColumn("org_id")
		projectID = postgres.StringColumn("project_id")
		widgetID  = postgres.StringColumn("widget_id")
		day       = postgres.DateColumn("day")
		runs      = postgres.IntegerColumn("runs")
		all       = postgres.ColumnList{orgID, projectID, widgetID, day, runs}
	)
	return &WidgetDailyRuns{
		Table:      postgres.NewTable(schema, tablePrefix+"widget_daily_runs", "widget_daily_runs", all...),
		OrgID:      orgID,
		ProjectID:  projectID,
		WidgetID:   widgetID,
		Day:        day,
		Runs:       runs,
		AllColumns: all,
	}
}
