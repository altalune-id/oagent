package entity

import "github.com/go-jet/jet/v2/postgres"

// Roles is the jet binding for the roles table.
type Roles struct {
	postgres.Table

	ID          postgres.ColumnString
	PublicID    postgres.ColumnString
	OrgID       postgres.ColumnString
	Name        postgres.ColumnString
	Description postgres.ColumnString
	Permissions postgres.ColumnString
	CreatedAt   postgres.ColumnTimestampz
	UpdatedAt   postgres.ColumnTimestampz

	AllColumns postgres.ColumnList
}

// NewRoles builds the roles binding.
func NewRoles(schema, tablePrefix string) *Roles {
	if schema == "" {
		schema = "public"
	}
	var (
		id          = postgres.StringColumn("id")
		publicID    = postgres.StringColumn("public_id")
		orgID       = postgres.StringColumn("org_id")
		name        = postgres.StringColumn("name")
		description = postgres.StringColumn("description")
		permissions = postgres.StringColumn("permissions")
		createdAt   = postgres.TimestampzColumn("created_at")
		updatedAt   = postgres.TimestampzColumn("updated_at")
		all         = postgres.ColumnList{id, publicID, orgID, name, description, permissions, createdAt, updatedAt}
	)
	return &Roles{
		Table:       postgres.NewTable(schema, tablePrefix+"roles", "roles", all...),
		ID:          id,
		PublicID:    publicID,
		OrgID:       orgID,
		Name:        name,
		Description: description,
		Permissions: permissions,
		CreatedAt:   createdAt,
		UpdatedAt:   updatedAt,
		AllColumns:  all,
	}
}
