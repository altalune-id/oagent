package mcpserver

import (
	"context"

	"github.com/google/uuid"

	"altalune.id/oagent/internal/oauthgrant"
)

// Grants keeps the OAuth grants of servers with AuthOAuth; *oauthgrant.Service is one.
type Grants interface {
	AccessToken(ctx context.Context, t oauthgrant.Target, resource string) (string, error)
	Revoke(ctx context.Context, t oauthgrant.Target, r oauthgrant.Reason) error
	Delete(ctx context.Context, t oauthgrant.Target) error
}

// Usage reports whether published agent versions grant tools of a server.
type Usage interface {
	ServerInUse(ctx context.Context, serverID uuid.UUID) (bool, error)
}

// Refs turns org and project public ids into ids and back for the handler.
type Refs interface {
	OrgID(ctx context.Context, publicID string) (id uuid.UUID, ok bool, err error)
	OrgPublicID(ctx context.Context, id uuid.UUID) (string, error)
	ProjectID(ctx context.Context, publicID string) (id, orgID uuid.UUID, ok bool, err error)
	ProjectPublicID(ctx context.Context, id uuid.UUID) (string, error)
}
