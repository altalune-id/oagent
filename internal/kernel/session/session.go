// Package session models the authenticated caller (Principal) and the store that keeps browser sessions.
package session

import (
	"context"
	"time"

	"github.com/google/uuid"

	"altalune.id/oagent/internal/kernel/tenant"
)

// Source names the credential a Principal came from.
type Source string

// The credential sources.
const (
	SourceLocal  Source = "local"
	SourceBasic  Source = "basic"
	SourceAPIKey Source = "apikey"
	SourceOIDC   Source = "oidc"
	SourceToken  Source = "token"
	SourceSystem Source = "system"
)

// System is the Principal of `oagent mcp` over stdio, pinned to orgID with the scopes an org-wide key may hold.
func System(orgID uuid.UUID) Principal {
	return Principal{Source: SourceSystem, Name: "stdio", ActiveOrgID: orgID, Scopes: []string{"*"}}
}

// Principal is the authenticated caller. SECURITY: Scopes, Operator and reach fields are rebuilt per request, never persisted.
type Principal struct {
	UserID          uuid.UUID
	KeyID           uuid.UUID
	KeyHint         string
	OwnerID         uuid.UUID
	Email           string
	Name            string
	AvatarURL       string
	Source          Source
	IDPIssuer       string
	IDPSubject      string
	IDToken         string
	Scopes          []string               `json:"-"`
	TokenScopes     []string               `json:"-"`
	Orgs            map[uuid.UUID][]string `json:"-"`
	Operator        bool                   `json:"-"`
	Staff           bool                   `json:"-"`
	Support         *Support               `json:",omitempty"`
	ActiveOrgID     uuid.UUID
	ActiveProjectID uuid.UUID
	ProjectIDs      []uuid.UUID `json:"-"`
	AllProjects     bool        `json:"-"`
	ResourceIDs     []uuid.UUID `json:"-"`
	Locale          string
	TermsAcceptedAt time.Time
	IssuedAt        time.Time
}

// IsPerson reports whether p is a signed-in person rather than a key or the shared basic credential.
func (p Principal) IsPerson() bool {
	return p.UserID != uuid.Nil && (p.Source == SourceLocal || p.Source == SourceOIDC || p.Source == SourceToken)
}

// ReadOnly reports whether p is in a support session whose mode only reads.
func (p Principal) ReadOnly() bool {
	return p.Support != nil && p.Support.Mode.ReadOnly()
}

func (p Principal) withoutAuthority() Principal {
	p.Scopes, p.TokenScopes, p.Orgs, p.Operator, p.Staff = nil, nil, nil, false, false
	p.ProjectIDs, p.AllProjects, p.ResourceIDs = nil, false, nil
	return p
}

// SupportMode names what a support session may do.
type SupportMode string

// SupportRead is the read-only support mode.
const SupportRead SupportMode = "read"

// SupportTTL is how long a support session lasts before it ends or is renewed.
const SupportTTL = 60 * time.Minute

// ReadOnly reports whether m only reads; every mode is read-only until a write mode exists.
func (m SupportMode) ReadOnly() bool {
	return true
}

// Support is a staff member's audited, time-boxed visit to one org, stored with the session. SECURITY: never proof of staff.
type Support struct {
	OrgID     uuid.UUID
	Reason    string
	Mode      SupportMode
	ExpiresAt time.Time
}

// Live reports whether s is an open visit at now.
func (s *Support) Live(now time.Time) bool {
	return s != nil && s.OrgID != uuid.Nil && now.Before(s.ExpiresAt)
}

type principalKey struct{}

// PrincipalInto returns ctx carrying p.
func PrincipalInto(ctx context.Context, p Principal) context.Context {
	return context.WithValue(ctx, principalKey{}, p)
}

// PrincipalFrom returns the Principal in ctx, or the zero Principal when there is none.
func PrincipalFrom(ctx context.Context) Principal {
	p, _ := ctx.Value(principalKey{}).(Principal)
	return p
}

// WithTenant returns ctx scoped to p's active org, project and user, or ctx unchanged when p has no active org.
func WithTenant(ctx context.Context, p Principal) context.Context {
	if p.ActiveOrgID == uuid.Nil {
		return ctx
	}
	return tenant.Into(ctx, tenant.Context{OrgID: p.ActiveOrgID, ProjectID: p.ActiveProjectID, UserID: p.UserID})
}

type sidKey struct{}

// SIDInto returns ctx carrying the id of the session the request came with.
func SIDInto(ctx context.Context, sid string) context.Context {
	return context.WithValue(ctx, sidKey{}, sid)
}

// SIDFrom returns the request's session id, if it came with one.
func SIDFrom(ctx context.Context) (string, bool) {
	sid, _ := ctx.Value(sidKey{}).(string)
	return sid, sid != ""
}

// Store keeps browser sessions by opaque id.
type Store interface {
	Save(ctx context.Context, sid string, p Principal, expiresAt time.Time) error
	Load(ctx context.Context, sid string) (Principal, bool, error)
	// Update replaces the Principal of p's live session sid and keeps its expiry; otherwise it is a *NotFoundError.
	Update(ctx context.Context, sid string, p Principal) error
	// LoadForUpdate returns the live session sid and locks its row until the transaction on ctx ends.
	LoadForUpdate(ctx context.Context, sid string) (Principal, bool, error)
	Delete(ctx context.Context, sid string) error
	DeleteByUser(ctx context.Context, userID uuid.UUID) error
	// DeleteByUserExcept removes every session of userID but keepSID.
	DeleteByUserExcept(ctx context.Context, userID uuid.UUID, keepSID string) error
	DeleteExpired(ctx context.Context) (int, error)
}
