package channel

import (
	"context"
	"encoding/json"
	"fmt"

	"altalune.id/oagent/internal/oauthgrant"
)

// Releaser deletes a token connection's GOpenWA webhook before its grant is revoked; it implements oauthgrant.Releaser.
type Releaser struct {
	store     Store
	registrar Registrar
}

// NewReleaser builds a Releaser that reads connections from store and deletes webhooks through registrar.
func NewReleaser(store Store, registrar Registrar) *Releaser {
	return &Releaser{store: store, registrar: registrar}
}

type release struct {
	BaseURL    string `json:"base_url"`
	Project    string `json:"project"`
	EndpointID string `json:"endpoint_id"`
}

// Snapshot returns the webhook to delete, or nil when the target is no token connection with a webhook.
func (r *Releaser) Snapshot(ctx context.Context, t oauthgrant.Target) (json.RawMessage, error) {
	c, err := r.store.ByID(ctx, t.ID)
	if IsNotFoundError(err) {
		return nil, nil
	}
	if err != nil {
		return nil, fmt.Errorf("channel: release snapshot: %w", err)
	}
	if c.CredentialKind != CredentialToken || c.WebhookEndpointID == "" {
		return nil, nil
	}
	return json.Marshal(release{BaseURL: c.BaseURL, Project: c.OpenWAProject, EndpointID: c.WebhookEndpointID})
}

// Release deletes the webhook that Snapshot named, with the grant's fresh access token.
func (r *Releaser) Release(ctx context.Context, data json.RawMessage, accessToken string) error {
	var d release
	if err := json.Unmarshal(data, &d); err != nil {
		return fmt.Errorf("channel: release: %w", err)
	}
	return r.registrar.DeleteWebhook(ctx, d.BaseURL, d.Project, d.EndpointID, accessToken)
}
