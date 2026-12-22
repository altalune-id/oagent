package oauthgrant

import "time"

// The recommended values.
const (
	PendingTTL       = 10 * time.Minute
	RefreshTimeout   = 10 * time.Second
	LockTimeout      = "15s"
	RevokeTimeout    = 10 * time.Second
	MaxMetadataBytes = 64 << 10
	CallbackPath     = "/integrations/oauth/callback"
	RevokeTarget     = "oauthgrant:revoke"
)
