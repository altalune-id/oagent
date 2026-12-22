package oauthgrant

import (
	"context"
	"crypto/sha256"
	"crypto/subtle"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"net/url"
	"slices"
	"strings"
	"sync"
	"time"

	"github.com/altalune-id/oidcrp"
	"github.com/google/uuid"

	"altalune.id/oagent/apperror"
	"altalune.id/oagent/internal/kernel/db"
	"altalune.id/oagent/internal/kernel/outbox"
	"altalune.id/oagent/internal/kernel/tenant"
	"altalune.id/oagent/internal/web/layout"
	"altalune.id/oagent/nanoid"
	"altalune.id/oagent/scope"
	"altalune.id/oagent/sealer"
)

// Service is the OAuth grant application service.
type Service struct {
	store      Store
	uow        db.Transactor
	unexpected apperror.UnexpectedFunc
	cfg        Config
	sealer     sealer.Sealer
	access     Access
	identity   Identity
	outbox     Enqueuer
	finishers  map[TargetKind]Finisher
	releasers  map[TargetKind]Releaser
	log        *slog.Logger
	now        func() time.Time

	newProvider func(resource string, scopes []string) provider
	mu          sync.Mutex
	providers   map[string]provider
}

// NewService builds a Service over store; it seals nothing until WithSealer.
func NewService(store Store, uow db.Transactor, unexpected apperror.UnexpectedFunc, cfg Config) *Service {
	s := &Service{
		store: store, uow: uow, unexpected: unexpected, cfg: cfg, sealer: sealer.Disabled(),
		finishers: map[TargetKind]Finisher{}, releasers: map[TargetKind]Releaser{},
		log: slog.Default(), now: time.Now, providers: map[string]provider{},
	}
	s.newProvider = s.buildProvider
	return s
}

// WithSealer seals and opens tokens with sl.
func (s *Service) WithSealer(sl sealer.Sealer) *Service {
	s.sealer = sl
	return s
}

// WithAccess reads member permissions through a.
func (s *Service) WithAccess(a Access) *Service {
	s.access = a
	return s
}

// WithIdentity reads a member's upstream IdP account through i.
func (s *Service) WithIdentity(i Identity) *Service {
	s.identity = i
	return s
}

// WithOutbox queues revokes through e.
func (s *Service) WithOutbox(e Enqueuer) *Service {
	s.outbox = e
	return s
}

// WithFinisher registers the finisher of kind.
func (s *Service) WithFinisher(kind TargetKind, f Finisher) *Service {
	s.finishers[kind] = f
	return s
}

// WithReleaser registers the releaser of kind.
func (s *Service) WithReleaser(kind TargetKind, r Releaser) *Service {
	s.releasers[kind] = r
	return s
}

// WithLogger logs through l.
func (s *Service) WithLogger(l *slog.Logger) *Service {
	s.log = l
	return s
}

// WithClock replaces the clock, for tests.
func (s *Service) WithClock(now func() time.Time) *Service {
	s.now = now
	return s
}

func hash(v string) []byte {
	sum := sha256.Sum256([]byte(v))
	return sum[:]
}

func refuse(reason RefusedReason, cause error) error {
	return &ConnectRefusedError{Reason: reason, Cause: cause}
}

// Begin starts a connect and returns the authorization URL to send the member to.
func (s *Service) Begin(ctx context.Context, in BeginInput) (string, error) {
	if err := validateBegin(in); err != nil {
		return "", err
	}
	perms, err := s.access.Permissions(ctx, in.OrgID, in.UserID)
	if err != nil {
		return "", fmt.Errorf("oauthgrant: begin: permissions: %w", err)
	}
	if !scope.Grants(perms, in.Permission) {
		return "", refuse(RefusedForbidden, nil)
	}
	if err := s.checkResource(ctx, in.Resource); err != nil {
		return "", err
	}

	scopes := append([]string{"openid"}, slices.DeleteFunc(slices.Clone(in.Scopes), func(v string) bool { return v == "openid" })...)
	p := s.providerFor(in.Resource, scopes)
	meta, err := p.Metadata(ctx)
	switch {
	case err != nil:
		return "", refuse(RefusedFailed, err)
	case !meta.AuthorizationResponseISSParams:
		return "", refuse(RefusedISSUnsupported, nil)
	case !slices.Contains(meta.CodeChallengeMethodsSupported, "S256"):
		return "", refuse(RefusedPKCEUnsupported, nil)
	}
	if slices.Contains(scopes, "offline_access") {
		sup, err := p.ScopesSupported(ctx)
		if err != nil {
			return "", refuse(RefusedFailed, err)
		}
		if sup != nil && !slices.Contains(sup, "offline_access") {
			return "", refuse(RefusedNoRefreshToken, nil)
		}
	}

	req, err := oidcrp.NewAuthRequest("", in.LoginHint)
	if err != nil {
		return "", fmt.Errorf("oauthgrant: begin: auth request: %w", err)
	}
	if err := s.savePending(ctx, in, scopes, req); err != nil {
		return "", err
	}
	u, err := p.AuthCodeURL(ctx, req)
	if err != nil {
		return "", refuse(RefusedFailed, err)
	}
	return u, nil
}

func validateBegin(in BeginInput) error {
	switch {
	case in.OrgID == uuid.Nil || in.ProjectID == uuid.Nil || in.UserID == uuid.Nil:
		return errors.New("oauthgrant: begin: the org, project and user ids are required")
	case in.SessionID == "":
		return errors.New("oauthgrant: begin: the session id is required")
	case in.Resource == "":
		return errors.New("oauthgrant: begin: the resource is required")
	case in.Permission == "":
		return errors.New("oauthgrant: begin: the permission is required")
	case !strings.HasPrefix(in.ReturnPath, "/"):
		return errors.New("oauthgrant: begin: the return path must start with a slash")
	}
	return nil
}

func (s *Service) savePending(ctx context.Context, in BeginInput, scopes []string, req oidcrp.AuthRequest) error {
	ctx = tenant.WithOrg(ctx, in.OrgID)
	now := s.now()
	id := uuid.Must(uuid.NewV7())
	sealed, err := sealVerifier(s.sealer, in.OrgID, id, req.CodeVerifier)
	if err != nil {
		return fmt.Errorf("oauthgrant: begin: %w", err)
	}
	pending := &Pending{
		ID: id, OrgID: in.OrgID, ProjectID: in.ProjectID, UserID: in.UserID,
		SessionHash: hash(in.SessionID), StateHash: hash(req.State), VerifierSealed: sealed, Nonce: req.Nonce,
		Issuer: s.cfg.Issuer, ClientID: s.cfg.ClientID, Resource: in.Resource, Scopes: scopes, Permission: in.Permission,
		Target: in.Target, ReturnPath: in.ReturnPath, ExpiresAt: now.Add(PendingTTL), CreatedAt: now,
	}
	err = s.uow.RunInTx(ctx, func(ctx context.Context) error {
		if err := s.store.SweepPending(ctx, now); err != nil {
			return err
		}
		return s.store.SavePending(ctx, pending)
	})
	if err != nil {
		return fmt.Errorf("oauthgrant: begin: save pending: %w", err)
	}
	return nil
}

// Complete finishes a connect from the callback's query and returns the console path to send the member back to.
func (s *Service) Complete(ctx context.Context, sid string, userID uuid.UUID, q url.Values) (string, error) {
	state := q.Get("state")
	if state == "" {
		return "", refuse(RefusedExpired, nil)
	}
	id, orgID, returnPath, err := s.store.ResolvePending(ctx, hash(state))
	if err != nil {
		if IsNotFoundError(err) {
			return "", refuse(RefusedExpired, err)
		}
		return "", fmt.Errorf("oauthgrant: complete: resolve pending: %w", err)
	}
	ctx = tenant.WithOrg(ctx, orgID)
	p, err := s.store.TakePending(ctx, id)
	if err != nil {
		if IsNotFoundError(err) {
			return returnPath, refuse(RefusedExpired, err)
		}
		return returnPath, fmt.Errorf("oauthgrant: complete: take pending: %w", err)
	}
	if !s.now().Before(p.ExpiresAt) {
		return p.ReturnPath, refuse(RefusedExpired, nil)
	}
	// SECURITY: a callback from another member or console session cannot redeem this member's code.
	if p.UserID != userID || subtle.ConstantTimeCompare(hash(sid), p.SessionHash) != 1 {
		return p.ReturnPath, refuse(RefusedExpired, nil)
	}
	if err := s.requirePermission(ctx, p, s.access.Permissions); err != nil {
		return p.ReturnPath, err
	}
	// SECURITY: the issuer and client the flow started with must still be the configured ones.
	if p.Issuer != s.cfg.Issuer || p.ClientID != s.cfg.ClientID {
		return p.ReturnPath, refuse(RefusedFailed, nil)
	}
	prov := s.providerFor(p.Resource, p.Scopes)
	meta, err := prov.Metadata(ctx)
	switch {
	case err != nil:
		return p.ReturnPath, refuse(RefusedFailed, err)
	case !meta.AuthorizationResponseISSParams:
		return p.ReturnPath, refuse(RefusedISSUnsupported, nil)
	}
	set, err := s.redeem(ctx, prov, p, state, q)
	if err != nil {
		return p.ReturnPath, err
	}
	if err := s.finish(ctx, p, set); err != nil {
		s.discard(ctx, p, set)
		return p.ReturnPath, err
	}
	return p.ReturnPath, nil
}

func (s *Service) requirePermission(
	ctx context.Context, p *Pending, read func(context.Context, uuid.UUID, uuid.UUID) ([]string, error),
) error {
	perms, err := read(ctx, p.OrgID, p.UserID)
	if err != nil {
		return fmt.Errorf("oauthgrant: complete: permissions: %w", err)
	}
	if !scope.Grants(perms, p.Permission) {
		return refuse(RefusedForbidden, nil)
	}
	return nil
}

func (s *Service) redeem(ctx context.Context, prov provider, p *Pending, state string, q url.Values) (*oidcrp.TokenSet, error) {
	verifier, err := openVerifier(s.sealer, p.OrgID, p.ID, p.VerifierSealed)
	if err != nil {
		return nil, refuse(RefusedFailed, err)
	}
	set, err := prov.ExchangeTokens(ctx, oidcrp.ParseCallback(q), oidcrp.AuthRequest{State: state, Nonce: p.Nonce, CodeVerifier: verifier})
	if err != nil {
		if oidcrp.ReasonOf(err) == oidcrp.ReasonCancelled {
			return nil, refuse(RefusedCancelled, err)
		}
		s.log.WarnContext(ctx, "oauthgrant: token exchange failed",
			slog.String("reason", string(oidcrp.ReasonOf(err))), slog.String("oauth_error", oidcrp.OAuthErrorOf(err)))
		return nil, refuse(RefusedFailed, err)
	}
	return set, nil
}

func (s *Service) finish(ctx context.Context, p *Pending, set *oidcrp.TokenSet) error {
	if set.RefreshToken == "" {
		return refuse(RefusedNoRefreshToken, nil)
	}
	for _, want := range p.Scopes {
		if want != "openid" && want != "offline_access" && !slices.Contains(set.Scopes, want) {
			return refuse(RefusedNarrowerScopes, nil)
		}
	}
	if set.IDToken == nil {
		return refuse(RefusedFailed, nil)
	}
	iss, sub, err := s.identity.IDP(ctx, p.UserID)
	if err != nil {
		return fmt.Errorf("oauthgrant: complete: identity: %w", err)
	}
	// SECURITY: the member connects their own upstream IdP account, never another one such as a service account.
	if sub == "" || strings.TrimSuffix(set.IDToken.Issuer, "/") != strings.TrimSuffix(iss, "/") || set.IDToken.Subject != sub {
		return refuse(RefusedIdentityMismatch, nil)
	}
	return s.uow.RunInTx(ctx, func(ctx context.Context) error {
		if err := s.requirePermission(ctx, p, s.access.PermissionsIn); err != nil {
			return err
		}
		f, ok := s.finishers[p.Target.Kind]
		if !ok {
			return refuse(RefusedFailed, nil)
		}
		targetID, err := f.Finish(ctx, Connection{
			OrgID: p.OrgID, ProjectID: p.ProjectID, UserID: p.UserID, Target: p.Target, Resource: p.Resource,
			Subject: set.IDToken.Subject, Email: verifiedEmail(set),
		})
		if err != nil {
			return err
		}
		return s.save(ctx, p, set, targetID)
	})
}

func verifiedEmail(set *oidcrp.TokenSet) string {
	if set.IDToken.EmailVerified {
		return set.IDToken.Email
	}
	return ""
}

func (s *Service) save(ctx context.Context, p *Pending, set *oidcrp.TokenSet, targetID uuid.UUID) error {
	t := Target{Kind: p.Target.Kind, ID: targetID}
	old, err := s.store.LockByTarget(ctx, t)
	if err != nil {
		return fmt.Errorf("oauthgrant: save: lock: %w", err)
	}
	id := uuid.Must(uuid.NewV7())
	if old != nil {
		id = old.ID
		if err := s.queueRevokeOf(ctx, old, false); err != nil {
			return err
		}
	}
	refresh, err := sealRefresh(s.sealer, p.OrgID, id, set.RefreshToken)
	if err != nil {
		return fmt.Errorf("oauthgrant: save: %w", err)
	}
	access, err := sealAccess(s.sealer, p.OrgID, id, set.AccessToken)
	if err != nil {
		return fmt.Errorf("oauthgrant: save: %w", err)
	}
	now := s.now()
	g := &Grant{
		ID: id, OrgID: p.OrgID, ProjectID: p.ProjectID, Target: t,
		Issuer: p.Issuer, Resource: p.Resource, ClientID: p.ClientID, Scopes: p.Scopes, Permission: p.Permission,
		Subject: set.IDToken.Subject, Email: verifiedEmail(set),
		RefreshSealed: refresh, AccessSealed: access, AccessExpiresAt: expiry(set),
		Status: StatusOK, ConnectedBy: p.UserID, CreatedAt: now, UpdatedAt: now,
	}
	if err := s.store.Save(ctx, g); err != nil {
		return fmt.Errorf("oauthgrant: save: %w", err)
	}
	return nil
}

func expiry(set *oidcrp.TokenSet) *time.Time {
	if set.ExpiresAt.IsZero() {
		return nil
	}
	at := set.ExpiresAt.UTC()
	return &at
}

// AccessToken returns a fresh access token for t, refreshing the grant once however many callers ask at the same time.
func (s *Service) AccessToken(ctx context.Context, t Target, resource string) (string, error) {
	start := s.now()
	g, err := s.store.ByTarget(ctx, t)
	if err != nil {
		if IsNotFoundError(err) {
			return "", &ReconnectNeededError{Reason: ReasonDisconnected, Cause: err}
		}
		return "", fmt.Errorf("oauthgrant: access token: %w", err)
	}
	if err := checkGrant(g, resource); err != nil {
		return "", err
	}
	if tok, ok := s.usable(g); ok {
		return tok, nil
	}
	var out refreshed
	err = s.uow.RunInTx(ctx, func(ctx context.Context) (err error) {
		out, err = s.refreshLocked(ctx, t, resource, start)
		return err
	})
	if err != nil {
		return "", err
	}
	return out.token, out.err
}

func checkGrant(g *Grant, resource string) error {
	if g.Status != StatusOK {
		return &ReconnectNeededError{Reason: g.LastError}
	}
	if g.Resource != resource {
		return &ReconnectNeededError{Reason: ReasonURLChanged}
	}
	return nil
}

func (s *Service) usable(g *Grant) (string, bool) {
	tok, ok := s.storedAccess(g)
	return tok, ok && s.accessFresh(g)
}

func (s *Service) storedAccess(g *Grant) (string, bool) {
	if len(g.AccessSealed) == 0 {
		return "", false
	}
	tok, err := openAccess(s.sealer, g.OrgID, g.ID, g.AccessSealed)
	return tok, err == nil && tok != ""
}

type refreshed struct {
	token string
	err   error
}

func (s *Service) refreshLocked(ctx context.Context, t Target, resource string, start time.Time) (refreshed, error) {
	g, err := s.store.LockByTarget(ctx, t)
	if err != nil {
		if db.IsLockNotAvailable(err) {
			return refreshed{}, &BusyError{Cause: err}
		}
		return refreshed{}, fmt.Errorf("oauthgrant: access token: lock: %w", err)
	}
	if g == nil {
		return refreshed{err: &ReconnectNeededError{Reason: ReasonDisconnected}}, nil
	}
	if err := checkGrant(g, resource); err != nil {
		return refreshed{err: err}, nil
	}
	if tok, ok := s.storedAccess(g); ok && (g.UpdatedAt.After(start) || s.accessFresh(g)) {
		return refreshed{token: tok}, nil
	}
	if g.Issuer != s.cfg.Issuer || g.ClientID != s.cfg.ClientID {
		if err := s.end(ctx, g, ReasonIssuerChanged, false); err != nil {
			return refreshed{}, err
		}
		return refreshed{err: &ReconnectNeededError{Reason: ReasonIssuerChanged}}, nil
	}
	rt, err := openRefresh(s.sealer, g.OrgID, g.ID, g.RefreshSealed)
	if err != nil {
		return refreshed{err: &ReconnectNeededError{Reason: ReasonInvalidGrant, Cause: err}}, nil
	}
	rctx, cancel := context.WithTimeout(ctx, RefreshTimeout)
	defer cancel()
	set, rerr := s.providerFor(g.Resource, g.Scopes).Refresh(rctx, oidcrp.TokenSet{RefreshToken: rt, Scopes: g.Scopes})
	if oidcrp.OAuthErrorOf(rerr) == "invalid_grant" {
		if err := s.end(ctx, g, ReasonInvalidGrant, false); err != nil {
			return refreshed{}, err
		}
		return refreshed{err: &ReconnectNeededError{Reason: ReasonInvalidGrant, Cause: rerr}}, nil
	}
	if set != nil {
		if err := s.saveRotated(ctx, g, set, rerr); err != nil {
			return refreshed{err: &ReconnectNeededError{Reason: ReasonInvalidGrant, Cause: err}}, nil
		}
	}
	if rerr != nil {
		return refreshed{err: fmt.Errorf("oauthgrant: refresh: %w", rerr)}, nil
	}
	return refreshed{token: set.AccessToken}, nil
}

func (s *Service) accessFresh(g *Grant) bool {
	return g.AccessExpiresAt == nil || g.AccessExpiresAt.Sub(s.now()) >= s.cfg.Headroom
}

func (s *Service) saveRotated(ctx context.Context, g *Grant, set *oidcrp.TokenSet, rerr error) error {
	refresh, err := sealRefresh(s.sealer, g.OrgID, g.ID, set.RefreshToken)
	if err != nil {
		return err
	}
	g.RefreshSealed = refresh
	g.AccessSealed, g.AccessExpiresAt = nil, nil
	if rerr == nil {
		if g.AccessSealed, err = sealAccess(s.sealer, g.OrgID, g.ID, set.AccessToken); err != nil {
			return err
		}
		g.AccessExpiresAt = expiry(set)
	}
	g.UpdatedAt = s.now()
	return s.store.Save(ctx, g)
}

// Find returns the grant view of t, or nil when t has none.
func (s *Service) Find(ctx context.Context, t Target) (*View, error) {
	g, err := s.store.ByTarget(ctx, t)
	if err != nil {
		if IsNotFoundError(err) {
			return nil, nil
		}
		return nil, fmt.Errorf("oauthgrant: find: %w", err)
	}
	return &View{
		Target: g.Target, Status: g.Status, LastError: g.LastError, Issuer: g.Issuer, Subject: g.Subject, Email: g.Email,
		ConnectedBy: g.ConnectedBy, CreatedAt: g.CreatedAt, UpdatedAt: g.UpdatedAt,
	}, nil
}

// Revoke ends the grant of t for r and queues its refresh token for revocation; an absent or ended grant is left alone.
func (s *Service) Revoke(ctx context.Context, t Target, r Reason) error {
	return s.uow.RunInTx(ctx, func(ctx context.Context) error {
		g, err := s.store.LockByTarget(ctx, t)
		if err != nil {
			return fmt.Errorf("oauthgrant: revoke: lock: %w", err)
		}
		if g == nil || g.Status != StatusOK {
			return nil
		}
		return s.end(ctx, g, r, true)
	})
}

// Delete removes the grant of t and queues its refresh token for revocation; an absent grant is left alone.
func (s *Service) Delete(ctx context.Context, t Target) error {
	return s.uow.RunInTx(ctx, func(ctx context.Context) error {
		g, err := s.store.LockByTarget(ctx, t)
		if err != nil {
			return fmt.Errorf("oauthgrant: delete: lock: %w", err)
		}
		if g == nil {
			return nil
		}
		if err := s.queueRevokeOf(ctx, g, true); err != nil {
			return err
		}
		return s.store.Delete(ctx, g.ID)
	})
}

// RevokeLostAccess ends every connected grant in orgID whose member lost the grant's permission; userID uuid.Nil checks every member.
func (s *Service) RevokeLostAccess(ctx context.Context, orgID, userID uuid.UUID) error {
	ctx = tenant.WithOrg(ctx, orgID)
	return s.uow.RunInTx(ctx, func(ctx context.Context) error {
		grants, err := s.store.LockConnected(ctx, orgID, userID)
		if err != nil {
			return fmt.Errorf("oauthgrant: revoke lost access: lock: %w", err)
		}
		held := map[uuid.UUID][]string{}
		for _, g := range grants {
			perms, ok := held[g.ConnectedBy]
			if !ok {
				if perms, err = s.access.Permissions(ctx, orgID, g.ConnectedBy); err != nil {
					return fmt.Errorf("oauthgrant: revoke lost access: permissions: %w", err)
				}
				held[g.ConnectedBy] = perms
			}
			if scope.Grants(perms, g.Permission) {
				continue
			}
			reason := ReasonPermissionLost
			if perms == nil {
				reason = ReasonMemberRemoved
			}
			if err := s.end(ctx, g, reason, true); err != nil {
				return err
			}
		}
		return nil
	})
}

func (s *Service) end(ctx context.Context, g *Grant, r Reason, revoke bool) error {
	if revoke {
		if err := s.queueRevokeOf(ctx, g, revoke); err != nil {
			return err
		}
	}
	g.Status, g.LastError = StatusReconnectNeeded, r
	g.RefreshSealed, g.AccessSealed, g.AccessExpiresAt = nil, nil, nil
	g.UpdatedAt = s.now()
	if err := s.store.Save(ctx, g); err != nil {
		return fmt.Errorf("oauthgrant: end grant: %w", err)
	}
	return nil
}

type releaseSpec struct {
	Kind     TargetKind
	Resource string
	Scopes   []string
	Data     json.RawMessage
}

func (s *Service) queueRevokeOf(ctx context.Context, g *Grant, release bool) error {
	if len(g.RefreshSealed) == 0 {
		return nil
	}
	token, err := openRefresh(s.sealer, g.OrgID, g.ID, g.RefreshSealed)
	if err != nil {
		s.log.WarnContext(ctx, "oauthgrant: refresh token is not revoked: it does not open", slog.String("reason", "unopenable"))
		return nil //nolint:nilerr // a token that does not open cannot be revoked; the caller still ends or deletes the grant
	}
	var rel *releaseSpec
	if r, ok := s.releasers[g.Target.Kind]; ok && release {
		data, err := r.Snapshot(ctx, g.Target)
		if err != nil {
			s.log.WarnContext(ctx, "oauthgrant: release snapshot failed",
				slog.String("kind", string(g.Target.Kind)), slog.String("reason", "snapshot"))
		} else if data != nil {
			rel = &releaseSpec{Kind: g.Target.Kind, Resource: g.Resource, Scopes: g.Scopes, Data: data}
		}
	}
	return s.queueRevoke(ctx, g.OrgID, g.ProjectID, g.Issuer, token, rel)
}

func (s *Service) queueRevoke(ctx context.Context, orgID, projectID uuid.UUID, issuer, refreshToken string, rel *releaseSpec) error {
	entryID := uuid.Must(uuid.NewV7())
	sealed, err := sealRevoke(s.sealer, orgID, entryID, refreshToken)
	if err != nil {
		return fmt.Errorf("oauthgrant: queue revoke: %w", err)
	}
	body := revokePayload{Issuer: issuer, Token: base64.RawURLEncoding.EncodeToString(sealed)}
	if rel != nil {
		body.Kind, body.Resource, body.Scopes, body.Release = string(rel.Kind), rel.Resource, rel.Scopes, rel.Data
	}
	payload, err := json.Marshal(body)
	if err != nil {
		return fmt.Errorf("oauthgrant: queue revoke: %w", err)
	}
	publicID, err := nanoid.New(21)
	if err != nil {
		return fmt.Errorf("oauthgrant: queue revoke: %w", err)
	}
	eventPublicID, err := nanoid.New(21)
	if err != nil {
		return fmt.Errorf("oauthgrant: queue revoke: %w", err)
	}
	ctx = tenant.WithProject(tenant.WithOrg(ctx, orgID), projectID)
	err = s.outbox.Enqueue(ctx, outbox.Entry{
		ID: entryID, PublicID: publicID, EventID: uuid.Must(uuid.NewV7()), EventPublicID: eventPublicID,
		OrgID: orgID, ProjectID: projectID, Target: RevokeTarget, Payload: payload,
	})
	if err != nil {
		return fmt.Errorf("oauthgrant: queue revoke: %w", err)
	}
	return nil
}

// RevokeDeliverer returns the outbox deliverer for entries with target RevokeTarget.
func (s *Service) RevokeDeliverer() *RevokeDeliverer { return &RevokeDeliverer{svc: s} }

// Web returns the callback handler.
func (s *Service) Web(kit layout.Kit) *Web { return &Web{kit: kit, svc: s} }
