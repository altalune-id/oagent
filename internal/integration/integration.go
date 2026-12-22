package integration

import (
	"altalune.id/oagent/internal/mcpserver"
	"altalune.id/oagent/internal/oauthgrant"
)

// Listing is one catalog entry: an MCP server oagent connects to through the deployment's OIDC issuer.
type Listing struct {
	ID          string
	Name        string
	Description string
	ToolPrefix  string
	Scopes      []string
	URL         string
}

// EntryStatus is a listing's state in one project.
type EntryStatus string

// The listing states.
const (
	StatusNotConnected    EntryStatus = "not_connected"
	StatusConnected       EntryStatus = "connected"
	StatusReconnectNeeded EntryStatus = "reconnect_needed"
)

// Entry is a listing with its server and grant in one project.
type Entry struct {
	Listing Listing
	Status  EntryStatus
	Reason  string
	Server  *mcpserver.Server
	Grant   *oauthgrant.View
}
