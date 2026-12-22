package oauthgrant

import (
	"context"
	"encoding/base64"
	"encoding/json"
	"log/slog"

	"github.com/altalune-id/oidcrp"

	"altalune.id/oagent/internal/kernel/outbox"
	"altalune.id/oagent/internal/kernel/tenant"
)

type revokePayload struct {
	Issuer string `json:"issuer"`
	Token  string `json:"token"`
}

func (s *Service) discard(ctx context.Context, p *Pending, set *oidcrp.TokenSet) {
	if set == nil || set.RefreshToken == "" {
		return
	}
	ctx = tenant.WithOrg(ctx, p.OrgID)
	err := s.uow.RunInTx(ctx, func(ctx context.Context) error {
		return s.queueRevoke(ctx, p.OrgID, p.ProjectID, p.Issuer, set.RefreshToken)
	})
	if err != nil {
		s.log.ErrorContext(ctx, "oauthgrant: the redeemed refresh token is not queued for revocation", slog.String("reason", "enqueue"))
	}
}

// RevokeDeliverer revokes queued refresh tokens at the issuer; boot routes outbox entries with target RevokeTarget to it.
type RevokeDeliverer struct{ svc *Service }

// Deliver revokes the refresh token of e at its issuer; a bad entry is dropped, and a failed request is returned so the outbox retries.
func (d *RevokeDeliverer) Deliver(ctx context.Context, e outbox.Entry) error {
	s := d.svc
	var payload revokePayload
	if err := json.Unmarshal(e.Payload, &payload); err != nil {
		s.log.ErrorContext(ctx, "oauthgrant: revoke entry dropped", slog.String("entry", e.PublicID), slog.String("reason", "payload"))
		return nil
	}
	if payload.Issuer != s.cfg.Issuer {
		s.log.WarnContext(ctx, "oauthgrant: revoke entry dropped", slog.String("entry", e.PublicID), slog.String("reason", "issuer"))
		return nil
	}
	sealed, err := base64.RawURLEncoding.DecodeString(payload.Token)
	if err != nil {
		s.log.ErrorContext(ctx, "oauthgrant: revoke entry dropped", slog.String("entry", e.PublicID), slog.String("reason", "payload"))
		return nil
	}
	token, err := openRevoke(s.sealer, e.OrgID, e.ID, sealed)
	if err != nil {
		s.log.ErrorContext(ctx, "oauthgrant: revoke entry dropped", slog.String("entry", e.PublicID), slog.String("reason", "unopenable"))
		return nil
	}
	rctx, cancel := context.WithTimeout(ctx, RevokeTimeout)
	defer cancel()
	return s.providerFor("", nil).Revoke(rctx, token, "refresh_token")
}
