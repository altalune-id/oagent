package entity

import "github.com/go-jet/jet/v2/postgres"

// OAuthPending is the jet binding for the oauth_pending table.
type OAuthPending struct {
	postgres.Table

	ID             postgres.ColumnString
	OrgID          postgres.ColumnString
	ProjectID      postgres.ColumnString
	UserID         postgres.ColumnString
	SessionHash    postgres.ColumnBytea
	StateHash      postgres.ColumnBytea
	VerifierSealed postgres.ColumnBytea
	Nonce          postgres.ColumnString
	Issuer         postgres.ColumnString
	ClientID       postgres.ColumnString
	Resource       postgres.ColumnString
	Scopes         postgres.ColumnString
	Permission     postgres.ColumnString
	TargetKind     postgres.ColumnString
	TargetRef      postgres.ColumnString
	ReturnPath     postgres.ColumnString
	ExpiresAt      postgres.ColumnTimestampz
	CreatedAt      postgres.ColumnTimestampz

	AllColumns postgres.ColumnList
}

// NewOAuthPending builds the oauth_pending binding.
func NewOAuthPending(schema, tablePrefix string) *OAuthPending {
	if schema == "" {
		schema = "public"
	}
	var (
		id             = postgres.StringColumn("id")
		orgID          = postgres.StringColumn("org_id")
		projectID      = postgres.StringColumn("project_id")
		userID         = postgres.StringColumn("user_id")
		sessionHash    = postgres.ByteaColumn("session_hash")
		stateHash      = postgres.ByteaColumn("state_hash")
		verifierSealed = postgres.ByteaColumn("verifier_sealed")
		nonce          = postgres.StringColumn("nonce")
		issuer         = postgres.StringColumn("issuer")
		clientID       = postgres.StringColumn("client_id")
		resource       = postgres.StringColumn("resource")
		scopes         = postgres.StringColumn("scopes")
		permission     = postgres.StringColumn("permission")
		targetKind     = postgres.StringColumn("target_kind")
		targetRef      = postgres.StringColumn("target_ref")
		returnPath     = postgres.StringColumn("return_path")
		expiresAt      = postgres.TimestampzColumn("expires_at")
		createdAt      = postgres.TimestampzColumn("created_at")
		all            = postgres.ColumnList{
			id, orgID, projectID, userID, sessionHash, stateHash, verifierSealed, nonce, issuer,
			clientID, resource, scopes, permission, targetKind, targetRef, returnPath, expiresAt, createdAt,
		}
	)
	return &OAuthPending{
		Table:          postgres.NewTable(schema, tablePrefix+"oauth_pending", "oauth_pending", all...),
		ID:             id,
		OrgID:          orgID,
		ProjectID:      projectID,
		UserID:         userID,
		SessionHash:    sessionHash,
		StateHash:      stateHash,
		VerifierSealed: verifierSealed,
		Nonce:          nonce,
		Issuer:         issuer,
		ClientID:       clientID,
		Resource:       resource,
		Scopes:         scopes,
		Permission:     permission,
		TargetKind:     targetKind,
		TargetRef:      targetRef,
		ReturnPath:     returnPath,
		ExpiresAt:      expiresAt,
		CreatedAt:      createdAt,
		AllColumns:     all,
	}
}
