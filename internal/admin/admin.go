// Package admin is platform administration for operators and staff: limits.
package admin

// Target names what a limit edit applies to: a plan, or one org, user or project by public id.
type Target struct {
	Plan      string
	OrgID     string
	UserID    string
	ProjectID string
}

func (t Target) kind() (kind, id string) {
	switch {
	case t.Plan != "":
		return "plan", t.Plan
	case t.OrgID != "":
		return "org", t.OrgID
	case t.UserID != "":
		return "user", t.UserID
	default:
		return "project", t.ProjectID
	}
}

// LimitRow is one catalogue key with its mode default, the plan's stored value and the value that applies.
type LimitRow struct {
	Key       string
	Subject   string
	Default   int64
	Plan      *int64
	Effective int64
}

// OverrideRow is one subject's override, named by the subject's public id.
type OverrideRow struct {
	SubjectKind string
	SubjectID   string
	SubjectName string
	Key         string
	Value       int64
}

// LimitList is a plan's limits and every override.
type LimitList struct {
	Plan      string
	Limits    []LimitRow
	Overrides []OverrideRow
}
