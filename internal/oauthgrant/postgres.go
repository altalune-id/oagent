package oauthgrant

import (
	"strings"
	"time"

	"github.com/google/uuid"

	"altalune.id/oagent/internal/kernel/db"
	"altalune.id/oagent/schema/entity"
)

type postgresStore struct {
	pool    db.Pool
	grants  *entity.OAuthGrants
	pending *entity.OAuthPending
	resolve string
}

// NewStore builds the Postgres store over pool.
func NewStore(pool db.Pool, schema, tablePrefix string) Store {
	if schema == "" {
		schema = "public"
	}
	return &postgresStore{
		pool:    pool,
		grants:  entity.NewOAuthGrants(schema, tablePrefix),
		pending: entity.NewOAuthPending(schema, tablePrefix),
		// NOTE: RawStatement because go-jet has no builder for a set-returning function in FROM position.
		resolve: `SELECT x.id AS "oauth_pending.id", x.org_id AS "oauth_pending.org_id", x.return_path AS "oauth_pending.return_path" FROM ` +
			schema + "." + tablePrefix + "resolve_oauth_pending_by_state(#stateHash) x",
	}
}

type grantRow struct {
	ID              uuid.UUID  `alias:"oauth_grants.id"`
	OrgID           uuid.UUID  `alias:"oauth_grants.org_id"`
	ProjectID       uuid.UUID  `alias:"oauth_grants.project_id"`
	TargetKind      string     `alias:"oauth_grants.target_kind"`
	TargetID        uuid.UUID  `alias:"oauth_grants.target_id"`
	Issuer          string     `alias:"oauth_grants.issuer"`
	Resource        string     `alias:"oauth_grants.resource"`
	ClientID        string     `alias:"oauth_grants.client_id"`
	Scopes          string     `alias:"oauth_grants.scopes"`
	Permission      string     `alias:"oauth_grants.permission"`
	Subject         string     `alias:"oauth_grants.subject"`
	Email           string     `alias:"oauth_grants.email"`
	RefreshSealed   []byte     `alias:"oauth_grants.refresh_sealed"`
	AccessSealed    []byte     `alias:"oauth_grants.access_sealed"`
	AccessExpiresAt *time.Time `alias:"oauth_grants.access_expires_at"`
	Status          string     `alias:"oauth_grants.status"`
	LastError       *string    `alias:"oauth_grants.last_error"`
	ConnectedBy     uuid.UUID  `alias:"oauth_grants.connected_by"`
	CreatedAt       time.Time  `alias:"oauth_grants.created_at"`
	UpdatedAt       time.Time  `alias:"oauth_grants.updated_at"`
}

func (r *grantRow) toGrant() *Grant {
	g := &Grant{
		ID:            r.ID,
		OrgID:         r.OrgID,
		ProjectID:     r.ProjectID,
		Target:        Target{Kind: TargetKind(r.TargetKind), ID: r.TargetID},
		Issuer:        r.Issuer,
		Resource:      r.Resource,
		ClientID:      r.ClientID,
		Scopes:        strings.Fields(r.Scopes),
		Permission:    r.Permission,
		Subject:       r.Subject,
		Email:         r.Email,
		RefreshSealed: r.RefreshSealed,
		AccessSealed:  r.AccessSealed,
		Status:        Status(r.Status),
		ConnectedBy:   r.ConnectedBy,
		CreatedAt:     r.CreatedAt.UTC(),
		UpdatedAt:     r.UpdatedAt.UTC(),
	}
	if r.AccessExpiresAt != nil {
		at := r.AccessExpiresAt.UTC()
		g.AccessExpiresAt = &at
	}
	if r.LastError != nil {
		g.LastError = Reason(*r.LastError)
	}
	return g
}

type pendingRow struct {
	ID             uuid.UUID `alias:"oauth_pending.id"`
	OrgID          uuid.UUID `alias:"oauth_pending.org_id"`
	ProjectID      uuid.UUID `alias:"oauth_pending.project_id"`
	UserID         uuid.UUID `alias:"oauth_pending.user_id"`
	SessionHash    []byte    `alias:"oauth_pending.session_hash"`
	StateHash      []byte    `alias:"oauth_pending.state_hash"`
	VerifierSealed []byte    `alias:"oauth_pending.verifier_sealed"`
	Nonce          string    `alias:"oauth_pending.nonce"`
	Issuer         string    `alias:"oauth_pending.issuer"`
	ClientID       string    `alias:"oauth_pending.client_id"`
	Resource       string    `alias:"oauth_pending.resource"`
	Scopes         string    `alias:"oauth_pending.scopes"`
	Permission     string    `alias:"oauth_pending.permission"`
	TargetKind     string    `alias:"oauth_pending.target_kind"`
	TargetRef      string    `alias:"oauth_pending.target_ref"`
	ReturnPath     string    `alias:"oauth_pending.return_path"`
	ExpiresAt      time.Time `alias:"oauth_pending.expires_at"`
	CreatedAt      time.Time `alias:"oauth_pending.created_at"`
}

func (r *pendingRow) toPending() *Pending {
	return &Pending{
		ID:             r.ID,
		OrgID:          r.OrgID,
		ProjectID:      r.ProjectID,
		UserID:         r.UserID,
		SessionHash:    r.SessionHash,
		StateHash:      r.StateHash,
		VerifierSealed: r.VerifierSealed,
		Nonce:          r.Nonce,
		Issuer:         r.Issuer,
		ClientID:       r.ClientID,
		Resource:       r.Resource,
		Scopes:         strings.Fields(r.Scopes),
		Permission:     r.Permission,
		Target:         PendingTarget{Kind: TargetKind(r.TargetKind), Ref: r.TargetRef},
		ReturnPath:     r.ReturnPath,
		ExpiresAt:      r.ExpiresAt.UTC(),
		CreatedAt:      r.CreatedAt.UTC(),
	}
}
