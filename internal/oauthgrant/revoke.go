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
	Issuer   string          `json:"issuer"`
	Token    string          `json:"token"`
	Kind     string          `json:"kind,omitempty"`
	Resource string          `json:"resource,omitempty"`
	Scopes   []string        `json:"scopes,omitempty"`
	Release  json.RawMessage `json:"release,omitempty"`
}

func (s *Service) discard(ctx context.Context, p *Pending, set *oidcrp.TokenSet) {
	if set == nil || set.RefreshToken == "" {
		return
	}
	ctx = tenant.WithOrg(ctx, p.OrgID)
	err := s.uow.RunInTx(ctx, func(ctx context.Context) error {
		return s.queueRevoke(ctx, p.OrgID, p.ProjectID, p.Issuer, set.RefreshToken, nil)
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
	if r, ok := s.releasers[TargetKind(payload.Kind)]; ok && len(payload.Release) > 0 {
		return d.release(ctx, e, payload, r, token)
	}
	rctx, cancel := context.WithTimeout(ctx, RevokeTimeout)
	defer cancel()
	return s.providerFor("", nil).Revoke(rctx, token, "refresh_token")
}

func (s *Service) revokeToken(ctx context.Context, token string) error {
	rctx, cancel := context.WithTimeout(ctx, RevokeTimeout)
	defer cancel()
	return s.providerFor("", nil).Revoke(rctx, token, "refresh_token")
}

func (d *RevokeDeliverer) release(ctx context.Context, e outbox.Entry, payload revokePayload, r Releaser, token string) error {
	s := d.svc
	fctx, cancel := context.WithTimeout(ctx, RefreshTimeout)
	defer cancel()
	set, err := s.providerFor(payload.Resource, payload.Scopes).Refresh(fctx, oidcrp.TokenSet{RefreshToken: token, Scopes: payload.Scopes})
	if oidcrp.OAuthErrorOf(err) == "invalid_grant" {
		d.skipped(ctx, e, payload, "invalid_grant")
		return nil
	}
	if err != nil && set == nil {
		return err
	}
	if err != nil {
		d.skipped(ctx, e, payload, "release_skipped")
	} else {
		lctx, lcancel := context.WithTimeout(ctx, RevokeTimeout)
		defer lcancel()
		if rerr := r.Release(lctx, payload.Release, set.AccessToken); rerr != nil {
			d.skipped(ctx, e, payload, "release_failed")
		}
	}
	next := set.RefreshToken
	if next == "" {
		next = token
	}
	return s.revokeToken(ctx, next)
}

func (d *RevokeDeliverer) skipped(ctx context.Context, e outbox.Entry, payload revokePayload, reason string) {
	d.svc.log.WarnContext(ctx, "oauthgrant: release not made",
		slog.String("entry", e.PublicID), slog.String("kind", payload.Kind), slog.String("reason", reason))
}
