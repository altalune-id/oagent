package entity

import "github.com/go-jet/jet/v2/postgres"

// OAuthGrants is the jet binding for the oauth_grants table.
type OAuthGrants struct {
	postgres.Table

	ID              postgres.ColumnString
	OrgID           postgres.ColumnString
	ProjectID       postgres.ColumnString
	TargetKind      postgres.ColumnString
	TargetID        postgres.ColumnString
	Issuer          postgres.ColumnString
	Resource        postgres.ColumnString
	ClientID        postgres.ColumnString
	Scopes          postgres.ColumnString
	Permission      postgres.ColumnString
	Subject         postgres.ColumnString
	Email           postgres.ColumnString
	RefreshSealed   postgres.ColumnBytea
	AccessSealed    postgres.ColumnBytea
	AccessExpiresAt postgres.ColumnTimestampz
	Status          postgres.ColumnString
	LastError       postgres.ColumnString
	ConnectedBy     postgres.ColumnString
	CreatedAt       postgres.ColumnTimestampz
	UpdatedAt       postgres.ColumnTimestampz

	AllColumns postgres.ColumnList
}

// NewOAuthGrants builds the oauth_grants binding.
func NewOAuthGrants(schema, tablePrefix string) *OAuthGrants {
	if schema == "" {
		schema = "public"
	}
	var (
		id              = postgres.StringColumn("id")
		orgID           = postgres.StringColumn("org_id")
		projectID       = postgres.StringColumn("project_id")
		targetKind      = postgres.StringColumn("target_kind")
		targetID        = postgres.StringColumn("target_id")
		issuer          = postgres.StringColumn("issuer")
		resource        = postgres.StringColumn("resource")
		clientID        = postgres.StringColumn("client_id")
		scopes          = postgres.StringColumn("scopes")
		permission      = postgres.StringColumn("permission")
		subject         = postgres.StringColumn("subject")
		email           = postgres.StringColumn("email")
		refreshSealed   = postgres.ByteaColumn("refresh_sealed")
		accessSealed    = postgres.ByteaColumn("access_sealed")
		accessExpiresAt = postgres.TimestampzColumn("access_expires_at")
		status          = postgres.StringColumn("status")
		lastError       = postgres.StringColumn("last_error")
		connectedBy     = postgres.StringColumn("connected_by")
		createdAt       = postgres.TimestampzColumn("created_at")
		updatedAt       = postgres.TimestampzColumn("updated_at")
		all             = postgres.ColumnList{
			id, orgID, projectID, targetKind, targetID, issuer, resource, clientID, scopes, permission,
			subject, email, refreshSealed, accessSealed, accessExpiresAt, status, lastError, connectedBy, createdAt, updatedAt,
		}
	)
	return &OAuthGrants{
		Table:           postgres.NewTable(schema, tablePrefix+"oauth_grants", "oauth_grants", all...),
		ID:              id,
		OrgID:           orgID,
		ProjectID:       projectID,
		TargetKind:      targetKind,
		TargetID:        targetID,
		Issuer:          issuer,
		Resource:        resource,
		ClientID:        clientID,
		Scopes:          scopes,
		Permission:      permission,
		Subject:         subject,
		Email:           email,
		RefreshSealed:   refreshSealed,
		AccessSealed:    accessSealed,
		AccessExpiresAt: accessExpiresAt,
		Status:          status,
		LastError:       lastError,
		ConnectedBy:     connectedBy,
		CreatedAt:       createdAt,
		UpdatedAt:       updatedAt,
		AllColumns:      all,
	}
}
