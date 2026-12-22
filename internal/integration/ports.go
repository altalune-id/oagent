package integration

import (
	"context"

	"github.com/google/uuid"

	"altalune.id/oagent/internal/mcpserver"
	"altalune.id/oagent/internal/oauthgrant"
)

// Servers reads and connects the project's MCP servers; *mcpserver.Service is one.
type Servers interface {
	List(ctx context.Context, projectID uuid.UUID) ([]*mcpserver.Server, error)
	ConnectCatalog(ctx context.Context, projectID uuid.UUID, in mcpserver.CatalogInput) (*mcpserver.Server, error)
}

// Grants starts connects and ends grants; *oauthgrant.Service is one.
type Grants interface {
	Begin(ctx context.Context, in oauthgrant.BeginInput) (string, error)
	Find(ctx context.Context, t oauthgrant.Target) (*oauthgrant.View, error)
	Revoke(ctx context.Context, t oauthgrant.Target, r oauthgrant.Reason) error
}

// Refs turns a project public id into its ids.
type Refs interface {
	ProjectID(ctx context.Context, publicID string) (id, orgID uuid.UUID, ok bool, err error)
}

// People names a member for the "connected by" line.
type People interface {
	Person(ctx context.Context, userID uuid.UUID) (publicID, name, email string, err error)
}
