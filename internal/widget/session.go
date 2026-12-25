package widget

import (
	"context"
	"log/slog"
	"slices"
	"strings"
	"time"

	"github.com/google/uuid"
	"go.opentelemetry.io/otel/attribute"
	"go.opentelemetry.io/otel/metric"

	"altalune.id/oagent/apperror"
	"altalune.id/oagent/internal/enduser"
	"altalune.id/oagent/internal/kernel/tenant"
)

const (
	publicIDLen    = 21
	personPrefix   = "person:"
	hashLen        = 64
	publicIDLetter = "abcdefghijklmnopqrstuvwxyzABCDEFGHIJKLMNOPQRSTUVWXYZ0123456789_-"
)

// Identity is the end-user identity a session of this kind speaks as.
func (k VisitorKind) Identity(value string) enduser.Identity {
	if k == VisitorAnonymous {
		return enduser.Identity{Kind: enduser.KindWidgetAnon, Value: value}
	}
	return enduser.Identity{Kind: enduser.KindAPIUser, Value: value}
}

// SessionRequest asks for an anonymous session: the page's Origin or an embed ticket, a returning visitor's secret and a claimed actor.
type SessionRequest struct{ Origin, Ticket, Visitor, Actor string }

// Grant is a new session token; Visitor is set for an anonymous one. SECURITY: never log either.
type Grant struct {
	Token     string
	ExpiresIn int32
	Visitor   string
	Epoch     int32
	// Identity is the visitor's opaque name; see Claims.
	Identity string
}

// Admission is the widget and visitor a live session token speaks for.
type Admission struct {
	Widget *Widget
	Kind   VisitorKind
	Value  string
	// Identity is what the token carries for the visitor.
	Identity string
}

// PublicConfig is what anyone may read of a widget; a switched-off one says only that it is off.
type PublicConfig struct {
	Enabled   bool    `json:"enabled"`
	Anonymous bool    `json:"anonymous,omitempty"`
	Signed    bool    `json:"signed,omitempty"`
	Config    *Config `json:"config,omitempty"`
}

// Departing is the visitor identity a logout ends; Prefix matches every actor of an anonymous secret.
type Departing struct {
	Widget *Widget
	Kind   VisitorKind
	Value  string
	Prefix bool
	// Proven means a session token named it; a secret alone does not show the visitor ever existed.
	Proven bool
}

// WithMeter counts the sessions minted and the credentials refused on m; a nil m counts nothing.
func (s *Service) WithMeter(m metric.Meter) *Service {
	s.minted = newCounter(m, "widget.sessions_minted", "Widget sessions minted.")
	s.mintRefused = newCounter(m, "widget.sessions_refused", "Widget session mints refused, by reason.")
	s.tokenRefused = newCounter(m, "widget.tokens_refused", "Widget credentials refused, by reason.")
	return s
}

func newCounter(m metric.Meter, name, description string) metric.Int64Counter {
	if m == nil {
		return nil
	}
	c, err := m.Int64Counter(name, metric.WithDescription(description))
	if err != nil {
		return nil
	}
	return c
}

func count(ctx context.Context, c metric.Int64Counter, key, value string) {
	if c != nil {
		c.Add(ctx, 1, metric.WithAttributes(attribute.String(key, value)))
	}
}

func (s *Service) refuseToken(ctx context.Context, reason TokenReason) error {
	count(ctx, s.tokenRefused, "reason", string(reason))
	return &TokenError{Reason: reason}
}

// RefusalReason says, to the project only, why a session mint answered not found.
type RefusalReason string

// The reasons a mint is refused.
const (
	RefusedUnconfigured RefusalReason = "unconfigured"
	RefusedUnknown      RefusalReason = "unknown"
	RefusedUnreachable  RefusalReason = "unreachable"
	RefusedDisabled     RefusalReason = "disabled"
	RefusedAnonymousOff RefusalReason = "anonymous_off"
	RefusedSignedOff    RefusalReason = "signed_off"
	RefusedOrigin       RefusalReason = "origin"
)

// RefuseMint counts and logs why a mint for key was refused, and returns the not found the caller answers with.
func (s *Service) RefuseMint(ctx context.Context, key string, reason RefusalReason) error {
	return s.refuseMint(ctx, key, reason)
}

// SECURITY: key is off the request, so only a well-formed id is logged.
func (s *Service) refuseMint(ctx context.Context, key string, reason RefusalReason, attrs ...slog.Attr) error {
	count(ctx, s.mintRefused, "reason", string(reason))
	if s.log != nil {
		if !validPublicID(key) {
			key = ""
		}
		attrs = append([]slog.Attr{slog.String("widget", key), slog.String("reason", string(reason))}, attrs...)
		s.log.LogAttrs(ctx, slog.LevelInfo, "widget: session refused", attrs...)
	}
	return &NotFoundError{}
}

func (s *Service) refuseOrigin(ctx context.Context, key, origin string) error {
	return s.refuseMint(ctx, key, RefusedOrigin, slog.String("origin", origin[:min(len(origin), MaxOriginLen)]))
}

func validPublicID(s string) bool {
	return len(s) == publicIDLen && strings.Trim(s, publicIDLetter) == ""
}

// Verify checks a session token's signature, type, life and widget key, with no database read.
func (s *Service) Verify(ctx context.Context, key, token string) (Claims, error) {
	claims, err := s.codec.openSession(token)
	if err != nil {
		te, _ := err.(*TokenError) //nolint:errorlint // openSession returns it unwrapped.
		return Claims{}, s.refuseToken(ctx, te.Reason)
	}
	if claims.Widget != key {
		return Claims{}, s.refuseToken(ctx, TokenWidget)
	}
	return claims, nil
}

// SECURITY: the row is read from the primary, so a switch, an epoch bump or a delete holds at once.
func (s *Service) byKey(ctx context.Context, key string) (context.Context, *Widget, error) {
	ref, err := s.store.Resolve(ctx, key)
	if err != nil {
		return ctx, nil, s.errOrReport(ctx, "widget: resolve", err)
	}
	ctx = tenant.Into(ctx, tenant.Context{OrgID: ref.OrgID, ProjectID: ref.ProjectID})
	w, err := s.store.ByID(ctx, ref.ID)
	if err != nil {
		return ctx, nil, s.errOrReport(ctx, "widget: get", err)
	}
	return ctx, w, nil
}

// SECURITY: a preview skips the switch and the mode, never the epoch; anything else needs both and, if anonymous, no revocation.
func (s *Service) Admit(ctx context.Context, c Claims) (Admission, error) {
	ctx, w, err := s.byKey(ctx, c.Widget)
	if IsNotFoundError(err) {
		return Admission{}, s.refuseToken(ctx, TokenWidget)
	}
	if err != nil {
		return Admission{}, err
	}
	if c.Epoch != w.TokenEpoch {
		return Admission{}, s.refuseToken(ctx, TokenEpoch)
	}
	switch {
	case c.Kind == VisitorPreview:
	case c.Kind == VisitorSigned && w.Enabled && w.AllowSigned:
	case c.Kind == VisitorAnonymous && w.Enabled && w.AllowAnonymous && len(c.Value) > hashLen:
		if err := s.notRevoked(ctx, w, c.Value[:hashLen]); err != nil {
			return Admission{}, err
		}
	default:
		return Admission{}, s.refuseToken(ctx, TokenOff)
	}
	return Admission{Widget: w, Kind: c.Kind, Value: c.Value, Identity: c.Identity}, nil
}

func (s *Service) notRevoked(ctx context.Context, w *Widget, hash string) error {
	revoked, err := s.store.Revoked(ctx, w.ID, hash)
	if err != nil {
		return s.errOrReport(ctx, "widget: revoked", err)
	}
	if revoked {
		return s.refuseToken(ctx, TokenRevoked)
	}
	return nil
}

// Config returns what anyone may read of the widget with key.
func (s *Service) Config(ctx context.Context, key string) (PublicConfig, error) {
	if !validPublicID(key) {
		return PublicConfig{}, &NotFoundError{}
	}
	_, w, err := s.byKey(ctx, key)
	if err != nil {
		return PublicConfig{}, err
	}
	if !w.Enabled || !s.usableSecret {
		return PublicConfig{}, nil
	}
	c := w.Config.Effective()
	return PublicConfig{Enabled: true, Anonymous: w.AllowAnonymous, Signed: w.AllowSigned, Config: &c}, nil
}

// EmbedTicket signs the short-lived proof that the embed page of w was served.
func (s *Service) EmbedTicket(ctx context.Context, w *Widget) (string, error) {
	now := s.codec.now()
	token, err := s.codec.signTicket(Claims{
		Widget: w.PublicID, Epoch: w.TokenEpoch, IssuedAt: now.Unix(), ExpiresAt: now.Add(ticketLife).Unix(),
	})
	if err != nil {
		return "", s.unexpected(ctx, "widget: embed ticket", err)
	}
	return token, nil
}

// StartSession mints an anonymous session and stores nothing. SECURITY: every refusal about the widget reads as not found.
func (s *Service) StartSession(ctx context.Context, key string, req SessionRequest) (Grant, error) {
	switch {
	case !s.usableSecret:
		return Grant{}, s.refuseMint(ctx, key, RefusedUnconfigured)
	case !validPublicID(key):
		return Grant{}, s.refuseMint(ctx, key, RefusedUnknown)
	case req.Origin == "null", req.Origin == "" && req.Ticket == "":
		return Grant{}, s.refuseOrigin(ctx, key, req.Origin)
	case req.Actor != "" && !enduser.ValidClaimedID(req.Actor):
		return Grant{}, apperror.Invalid("actor", apperror.FieldInvalidFormat)
	case req.Visitor != "" && !validVisitorSecret(req.Visitor):
		return Grant{}, s.refuseToken(ctx, TokenMalformed)
	}
	var ticket *Claims
	if req.Ticket != "" {
		c, err := s.codec.openTicket(req.Ticket)
		if err != nil || c.Widget != key {
			return Grant{}, s.refuseToken(ctx, TokenType)
		}
		ticket = &c
	}
	ctx, w, err := s.byKey(ctx, key)
	switch {
	case IsNotFoundError(err):
		return Grant{}, s.refuseMint(ctx, key, RefusedUnknown)
	case err != nil:
		return Grant{}, err
	case !w.Enabled:
		return Grant{}, s.refuseMint(ctx, key, RefusedDisabled)
	case !w.AllowAnonymous:
		return Grant{}, s.refuseMint(ctx, key, RefusedAnonymousOff)
	case ticket != nil && ticket.Epoch != w.TokenEpoch:
		return Grant{}, s.refuseToken(ctx, TokenEpoch)
	case ticket == nil && !slices.Contains(w.AllowedOrigins, req.Origin):
		return Grant{}, s.refuseOrigin(ctx, key, req.Origin)
	}
	secret := req.Visitor
	if secret == "" {
		if secret, err = newVisitorSecret(); err != nil {
			return Grant{}, s.unexpected(ctx, "widget: visitor secret", err)
		}
	}
	hash := visitorHash(w.ID, w.TokenEpoch, secret)
	if req.Visitor != "" {
		if err := s.notRevoked(ctx, w, hash); err != nil {
			return Grant{}, err
		}
	}
	g, err := s.grant(ctx, w, VisitorAnonymous, hash+":"+req.Actor, s.codec.visitorIdentity(w.ID, VisitorAnonymous, secret, req.Actor))
	g.Visitor = secret
	return g, err
}

// IssueSigned mints a session for a user the caller's backend signed in; the caller has checked that it reaches ref.
func (s *Service) IssueSigned(ctx context.Context, ref Ref, user string) (Grant, error) {
	if !enduser.ValidClaimedID(user) {
		return Grant{}, apperror.Invalid("user", apperror.FieldInvalidFormat)
	}
	ctx = tenant.Into(ctx, tenant.Context{OrgID: ref.OrgID, ProjectID: ref.ProjectID})
	w, err := s.store.ByID(ctx, ref.ID)
	if IsNotFoundError(err) {
		return Grant{}, s.refuseMint(ctx, "", RefusedUnknown)
	}
	if err != nil {
		return Grant{}, s.errOrReport(ctx, "widget: get", err)
	}
	switch {
	case !s.usableSecret:
		return Grant{}, s.refuseMint(ctx, w.PublicID, RefusedUnconfigured)
	case !w.Enabled:
		return Grant{}, s.refuseMint(ctx, w.PublicID, RefusedDisabled)
	case !w.AllowSigned:
		return Grant{}, s.refuseMint(ctx, w.PublicID, RefusedSignedOff)
	}
	return s.grant(ctx, w, VisitorSigned, user, s.codec.visitorIdentity(w.ID, VisitorSigned, user, ""))
}

// IssuePreview mints a member's own session on a widget, on or off; the caller has checked that the member may run the agent.
func (s *Service) IssuePreview(ctx context.Context, id uuid.UUID, memberPublicID string) (Grant, error) {
	w, err := s.store.ByID(ctx, id)
	if err != nil {
		return Grant{}, s.errOrReport(ctx, "widget: get", err)
	}
	if !s.usableSecret {
		return Grant{}, &SigningSecretUnsetError{}
	}
	value := personPrefix + memberPublicID
	return s.grant(ctx, w, VisitorPreview, value, s.codec.visitorIdentity(w.ID, VisitorPreview, value, ""))
}

func (s *Service) grant(ctx context.Context, w *Widget, kind VisitorKind, value, identity string) (Grant, error) {
	now := s.codec.now()
	token, err := s.codec.signSession(Claims{
		Widget: w.PublicID, Epoch: w.TokenEpoch, Kind: kind, Value: value, Identity: identity,
		IssuedAt: now.Unix(), ExpiresAt: now.Add(sessionLife).Unix(),
	})
	if err != nil {
		return Grant{}, s.unexpected(ctx, "widget: sign session", err)
	}
	count(ctx, s.minted, "kind", string(kind))
	return Grant{Token: token, ExpiresIn: int32(sessionLife / time.Second), Epoch: w.TokenEpoch, Identity: identity}, nil
}

// Departing names the visitor a logout ends, from a live session token or else the visitor secret; nil names nobody.
func (s *Service) Departing(ctx context.Context, key, token, secret string) (*Departing, error) {
	var claims *Claims
	if token != "" {
		if c, err := s.Verify(ctx, key, token); err == nil {
			claims = &c
		}
	}
	if claims == nil && !validVisitorSecret(secret) {
		return nil, s.refuseToken(ctx, TokenMalformed)
	}
	// SECURITY: an unknown widget names nobody, so a logout answers for it as for a switched-off one.
	if !validPublicID(key) {
		return nil, nil
	}
	_, w, err := s.byKey(ctx, key)
	if IsNotFoundError(err) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	if claims != nil && claims.Epoch == w.TokenEpoch {
		d := &Departing{Widget: w, Kind: claims.Kind, Value: claims.Value, Proven: true}
		if claims.Kind == VisitorAnonymous && len(claims.Value) > hashLen {
			d.Value, d.Prefix = claims.Value[:hashLen], true
		}
		return d, nil
	}
	// SECURITY: a live token names its own visitor; a secret sent with it is not read.
	if validVisitorSecret(secret) {
		return &Departing{Widget: w, Kind: VisitorAnonymous, Value: visitorHash(w.ID, w.TokenEpoch, secret), Prefix: true}, nil
	}
	return nil, s.refuseToken(ctx, TokenEpoch)
}

// Revoke ends an anonymous visitor's secret and tokens; a signed or preview session has nothing to revoke.
func (s *Service) Revoke(ctx context.Context, d Departing) error {
	if d.Kind != VisitorAnonymous || len(d.Value) != hashLen {
		return nil
	}
	ctx = tenant.Into(ctx, tenant.Context{OrgID: d.Widget.OrgID, ProjectID: d.Widget.ProjectID})
	if err := s.store.Revoke(ctx, d.Widget, d.Value, s.codec.now().UTC()); err != nil {
		return s.errOrReport(ctx, "widget: revoke visitor", err)
	}
	return nil
}
