// Package oauthgrant owns OAuth grants: pending authorizations, the callback, single-flight refresh, revoke and the lost-access recheck.
package oauthgrant

import (
	"time"

	"github.com/google/uuid"
)

// TargetKind names what a grant authenticates.
type TargetKind string

// The target kinds.
const (
	TargetMCPServer         TargetKind = "mcp_server"
	TargetChannelConnection TargetKind = "channel_connection"
)

// Target is the one row a grant belongs to.
type Target struct {
	Kind TargetKind
	ID   uuid.UUID
}

// Status is a grant's state.
type Status string

// The grant states.
const (
	StatusOK              Status = "ok"
	StatusReconnectNeeded Status = "reconnect_needed"
)

// Reason is why a grant needs a reconnect; it is stored in last_error and never carries upstream text.
type Reason string

// The reasons a grant ends.
const (
	ReasonInvalidGrant   Reason = "invalid_grant"
	ReasonDisconnected   Reason = "disconnected"
	ReasonMemberRemoved  Reason = "member_removed"
	ReasonPermissionLost Reason = "permission_lost"
	ReasonURLChanged     Reason = "url_changed"
	ReasonIssuerChanged  Reason = "issuer_changed"
)

// Grant is the aggregate: one target's sealed tokens at one issuer, acting as the member who connected it.
type Grant struct {
	ID, OrgID, ProjectID uuid.UUID
	Target               Target
	Issuer, Resource     string
	ClientID             string
	Scopes               []string
	Permission           string
	Subject, Email       string
	RefreshSealed        []byte
	AccessSealed         []byte
	AccessExpiresAt      *time.Time
	Status               Status
	LastError            Reason
	ConnectedBy          uuid.UUID
	CreatedAt, UpdatedAt time.Time
}

// View is a grant without its tokens, for surfaces.
type View struct {
	Target               Target
	Status               Status
	LastError            Reason
	Issuer, Subject      string
	Email                string
	ConnectedBy          uuid.UUID
	CreatedAt, UpdatedAt time.Time
}

// PendingTarget is what a connect is for before its target row exists: a kind and a consumer-defined reference.
type PendingTarget struct {
	Kind TargetKind
	Ref  string
}

// Pending is one started connect: single use, bound to the member and the console session.
type Pending struct {
	ID, OrgID, ProjectID, UserID uuid.UUID
	SessionHash, StateHash       []byte
	VerifierSealed               []byte
	Nonce                        string
	Issuer, ClientID, Resource   string
	Scopes                       []string
	Permission                   string
	Target                       PendingTarget
	ReturnPath                   string
	ExpiresAt, CreatedAt         time.Time
}

// BeginInput starts a connect for the member on ctx's console session.
type BeginInput struct {
	OrgID, ProjectID, UserID uuid.UUID
	SessionID                string
	LoginHint                string
	Target                   PendingTarget
	Resource                 string
	// Scopes are the resource scopes plus offline_access; Begin prepends openid.
	Scopes     []string
	Permission string
	ReturnPath string
}

// Connection is a completed authorization a Finisher attaches to its target.
type Connection struct {
	OrgID, ProjectID, UserID uuid.UUID
	Target                   PendingTarget
	Resource                 string
	Subject, Email           string
}
