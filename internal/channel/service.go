package channel

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"slices"
	"strings"
	"time"

	"github.com/google/uuid"

	"altalune.id/oagent/apperror"
	"altalune.id/oagent/internal/kernel/authz"
	"altalune.id/oagent/internal/kernel/db"
	"altalune.id/oagent/internal/kernel/events"
	"altalune.id/oagent/internal/kernel/session"
	"altalune.id/oagent/internal/kernel/tenant"
	"altalune.id/oagent/internal/oauthgrant"
	"altalune.id/oagent/scheduler"
	"altalune.id/oagent/sealer"
)

// Service manages channel connections: their settings, sealed secrets and events.
type Service struct {
	store        Store
	uow          db.Transactor
	unexpected   apperror.UnexpectedFunc
	sealer       sealer.Sealer
	publisher    Publisher
	refs         Refs
	allowPrivate bool
	log          *slog.Logger
	grants       Grants
	registrar    Registrar
}

// NewService builds a Service over store that names projects and agents in events through refs; it seals nothing until WithSealer.
func NewService(store Store, uow db.Transactor, refs Refs, unexpected apperror.UnexpectedFunc) *Service {
	if refs == nil {
		panic("channel: NewService needs Refs")
	}
	return &Service{store: store, uow: uow, refs: refs, unexpected: unexpected, sealer: sealer.Disabled(), log: slog.Default()}
}

// WithSealer seals and opens secrets with sl.
func (s *Service) WithSealer(sl sealer.Sealer) *Service {
	s.sealer = sl
	return s
}

// WithPublisher emits every write's event through p, inside the write's unit of work.
func (s *Service) WithPublisher(p Publisher) *Service {
	s.publisher = p
	return s
}

// WithAllowPrivateHosts lets base URLs use http, for an operator who runs GOpenWA on a private network.
func (s *Service) WithAllowPrivateHosts(allow bool) *Service {
	s.allowPrivate = allow
	return s
}

// WithGrants keeps token connections' OAuth grants in g; only boot's grant wiring calls it, so it stays unset without OIDC.
func (s *Service) WithGrants(g Grants) *Service {
	s.grants = g
	return s
}

// WithRegistrar sets token connections up on their provider through r.
func (s *Service) WithRegistrar(r Registrar) *Service {
	s.registrar = r
	return s
}

// TokenConnect reports whether connections can sign in: grants and a registrar are both set.
func (s *Service) TokenConnect() bool { return s.grants != nil && s.registrar != nil }

// WithLogger logs through l.
func (s *Service) WithLogger(l *slog.Logger) *Service {
	s.log = l
	return s
}

// Create stores agentID's connection with its device key sealed and emits its event; SetSecret adds the signing secret.
func (s *Service) Create(ctx context.Context, projectID, agentID uuid.UUID, in Input, deviceKey string) (*Connection, error) {
	tc, err := tenant.From(ctx)
	if err != nil {
		return nil, err
	}
	deviceKey = strings.TrimSpace(deviceKey)
	if deviceKey == "" {
		return nil, &SecretRequiredError{}
	}
	c, err := New(tc.OrgID, projectID, agentID, in, time.Now(), AllowPrivateHosts(s.allowPrivate))
	if err != nil {
		return nil, err
	}
	if c.DeviceKeySealed, err = seal(s.sealer, c, slotDeviceKey, deviceKey); err != nil {
		return nil, s.errOrReport(ctx, "channel: seal", &SecretsUnavailableError{Cause: err})
	}
	err = s.uow.RunInTx(ctx, func(ctx context.Context) error {
		if err := s.store.Insert(ctx, c); err != nil {
			return err
		}
		return s.publish(ctx, events.ChannelConnectionCreated, c)
	})
	if err != nil {
		return nil, s.errOrReport(ctx, "channel: create", err)
	}
	return c, nil
}

// CreateToken stores agentID's token connection in StatusSetup and emits its event; it has no device until Bind.
func (s *Service) CreateToken(ctx context.Context, projectID, agentID uuid.UUID, in Input) (*Connection, error) {
	tc, err := tenant.From(ctx)
	if err != nil {
		return nil, err
	}
	if !s.TokenConnect() {
		return nil, &InvalidError{Field: "credential"}
	}
	if !tokenSchemeAllowed(strings.TrimSpace(in.BaseURL)) {
		return nil, &InvalidError{Field: "base_url"}
	}
	c, err := NewToken(tc.OrgID, projectID, agentID, in, time.Now(), AllowPrivateHosts(s.allowPrivate))
	if err != nil {
		return nil, err
	}
	err = s.uow.RunInTx(ctx, func(ctx context.Context) error {
		if err := s.store.Insert(ctx, c); err != nil {
			return err
		}
		return s.publish(ctx, events.ChannelConnectionCreated, c)
	})
	if err != nil {
		return nil, s.errOrReport(ctx, "channel: create token", err)
	}
	return c, nil
}

// Finish implements oauthgrant.Finisher: it returns the target connection's id, switching a key connection to a token one.
func (s *Service) Finish(ctx context.Context, c oauthgrant.Connection) (uuid.UUID, error) {
	ref, err := s.store.Resolve(ctx, c.Target.Ref)
	if IsNotFoundError(err) || (err == nil && (ref.OrgID != c.OrgID || ref.ProjectID != c.ProjectID)) {
		return uuid.Nil, &oauthgrant.ConnectRefusedError{Reason: oauthgrant.RefusedFailed}
	}
	if err != nil {
		return uuid.Nil, s.errOrReport(ctx, "channel: finish", err)
	}
	conn, err := s.store.ByID(ctx, ref.ID)
	if err != nil {
		return uuid.Nil, s.errOrReport(ctx, "channel: finish", err)
	}
	if c.Resource != APIResource(conn.BaseURL) {
		return uuid.Nil, &oauthgrant.ConnectRefusedError{Reason: oauthgrant.RefusedResourceMismatch}
	}
	if conn.CredentialKind == CredentialKey {
		conn.CredentialKind, conn.DeviceKeySealed, conn.UpdatedAt = CredentialToken, nil, time.Now().UTC()
		if err := s.store.Update(ctx, conn); err != nil {
			return uuid.Nil, s.errOrReport(ctx, "channel: finish", err)
		}
		if err := s.publish(ctx, events.ChannelConnectionUpdated, conn); err != nil {
			return uuid.Nil, s.errOrReport(ctx, "channel: finish", err)
		}
	}
	return conn.ID, nil
}

func (s *Service) tokenConn(ctx context.Context, id uuid.UUID) (*Connection, string, error) {
	c, err := s.Get(ctx, id)
	if err != nil {
		return nil, "", err
	}
	if c.CredentialKind != CredentialToken || !s.TokenConnect() {
		return nil, "", &InvalidError{Field: "credential"}
	}
	v, err := s.GrantView(ctx, c)
	if err != nil {
		return nil, "", s.errOrReport(ctx, "channel: token", err)
	}
	// SECURITY: only the member who connected may spend the connection's grant.
	if me := session.PrincipalFrom(ctx).UserID; v == nil || me == uuid.Nil || v.ConnectedBy != me {
		return nil, "", &authz.ForbiddenError{}
	}
	token, err := s.deviceKey(ctx, c)
	if err != nil {
		return nil, "", s.errOrReport(ctx, "channel: token", err)
	}
	return c, token, nil
}

func (s *Service) pickerErr(ctx context.Context, message string, err error) error {
	if IsKeyRefusedError(err) {
		return &AccountUnknownError{}
	}
	return s.errOrReport(ctx, message, err)
}

// Orgs lists the GOpenWA orgs of the person who signed in for a token connection.
func (s *Service) Orgs(ctx context.Context, id uuid.UUID) ([]ProviderOrg, error) {
	c, token, err := s.tokenConn(ctx, id)
	if err != nil {
		return nil, err
	}
	out, err := s.registrar.Orgs(ctx, *c, token)
	return out, s.pickerErr(ctx, "channel: orgs", err)
}

// Projects lists the person's GOpenWA projects in org.
func (s *Service) Projects(ctx context.Context, id uuid.UUID, org string) ([]ProviderProject, error) {
	c, token, err := s.tokenConn(ctx, id)
	if err != nil {
		return nil, err
	}
	out, err := s.registrar.Projects(ctx, *c, token, org)
	return out, s.pickerErr(ctx, "channel: projects", err)
}

// Devices lists the person's GOpenWA devices in project.
func (s *Service) Devices(ctx context.Context, id uuid.UUID, project string) ([]ProviderDevice, error) {
	c, token, err := s.tokenConn(ctx, id)
	if err != nil {
		return nil, err
	}
	out, err := s.registrar.Devices(ctx, *c, token, project)
	return out, s.pickerErr(ctx, "channel: devices", err)
}

// Bind pins a token connection to one of the person's devices and registers its webhook there.
func (s *Service) Bind(ctx context.Context, id uuid.UUID, in BindInput) (*Connection, error) {
	c, token, err := s.tokenConn(ctx, id)
	if err != nil {
		return nil, err
	}
	if err := s.checkPins(ctx, c, token, in); err != nil {
		return nil, err
	}
	if c.WebhookEndpointID != "" && (c.OpenWAProject != in.OpenWAProject || c.DeviceID != in.DeviceID) {
		if err := s.registrar.DeleteWebhook(ctx, c.BaseURL, c.OpenWAProject, c.WebhookEndpointID, token); err != nil {
			return nil, s.pickerErr(ctx, "channel: bind", err)
		}
	}
	next := *c
	next.OpenWAOrg, next.OpenWAProject, next.DeviceID = in.OpenWAOrg, in.OpenWAProject, in.DeviceID
	ep, err := s.registrar.RegisterWebhook(ctx, next, token, in.WebhookURL)
	if err != nil {
		return nil, s.pickerErr(ctx, "channel: bind", err)
	}
	out, err := s.change(ctx, id, func(_ context.Context, c *Connection) error {
		c.OpenWAOrg, c.OpenWAProject, c.DeviceID, c.WebhookEndpointID = next.OpenWAOrg, next.OpenWAProject, next.DeviceID, ep.ID
		c.SigningSecondarySealed = nil
		sealed, err := seal(s.sealer, c, slotPrimary, ep.Secret)
		if err != nil {
			return &SecretsUnavailableError{Cause: err}
		}
		c.SigningPrimarySealed = sealed
		if c.Status == StatusSetup {
			c.Status = StatusActive
		}
		c.UpdatedAt = time.Now().UTC()
		return nil
	}, nil)
	if err != nil {
		if ep.ID == c.WebhookEndpointID {
			return nil, err
		}
		if derr := s.registrar.DeleteWebhook(ctx, next.BaseURL, next.OpenWAProject, ep.ID, token); derr != nil {
			s.log.WarnContext(ctx, "channel: webhook not removed after a failed bind", "connection", c.PublicID, "err", derr.Error())
		}
		return nil, err
	}
	return out, nil
}

func (s *Service) checkPins(ctx context.Context, c *Connection, token string, in BindInput) error {
	orgs, err := s.registrar.Orgs(ctx, *c, token)
	if err != nil {
		return s.pickerErr(ctx, "channel: bind", err)
	}
	if !slices.ContainsFunc(orgs, func(o ProviderOrg) bool { return o.ID == in.OpenWAOrg }) {
		return &InvalidError{Field: "openwa_org"}
	}
	projects, err := s.registrar.Projects(ctx, *c, token, in.OpenWAOrg)
	if err != nil {
		return s.pickerErr(ctx, "channel: bind", err)
	}
	if !slices.ContainsFunc(projects, func(p ProviderProject) bool { return p.ID == in.OpenWAProject }) {
		return &InvalidError{Field: "openwa_project"}
	}
	devices, err := s.registrar.Devices(ctx, *c, token, in.OpenWAProject)
	if err != nil {
		return s.pickerErr(ctx, "channel: bind", err)
	}
	if !slices.ContainsFunc(devices, func(d ProviderDevice) bool { return d.ID == in.DeviceID }) {
		return &InvalidError{Field: "device_id"}
	}
	return nil
}

// Get loads a connection of the bound org.
func (s *Service) Get(ctx context.Context, id uuid.UUID) (*Connection, error) {
	c, err := s.store.ByID(ctx, id)
	return c, s.errOrReport(ctx, "channel: get", err)
}

// List lists a project's connections.
func (s *Service) List(ctx context.Context, projectID uuid.UUID) ([]*Connection, error) {
	out, err := s.store.List(ctx, projectID)
	return out, s.errOrReport(ctx, "channel: list", err)
}

// Update replaces a connection's settings; a nil deviceKey keeps the stored key, which a new base URL or device refuses.
func (s *Service) Update(ctx context.Context, id uuid.UUID, in Input, deviceKey *string) (*Connection, error) {
	var toKey bool
	edit := func(ctx context.Context, c *Connection) error {
		old, wasToken := *c, c.CredentialKind == CredentialToken
		if err := c.Apply(in, time.Now(), AllowPrivateHosts(s.allowPrivate)); err != nil {
			return err
		}
		if wasToken {
			var err error
			toKey, err = s.updateToken(c, old, deviceKey)
			return err
		}
		// SECURITY: the stored key never goes to a new address; whoever moves the connection supplies the key for it.
		if deviceKey == nil && (c.BaseURL != old.BaseURL || c.DeviceID != old.DeviceID) {
			return &SecretRequiredError{}
		}
		if deviceKey == nil {
			return nil
		}
		key := strings.TrimSpace(*deviceKey)
		if key == "" {
			return &SecretRequiredError{}
		}
		sealed, err := seal(s.sealer, c, slotDeviceKey, key)
		if err != nil {
			return &SecretsUnavailableError{Cause: err}
		}
		c.DeviceKeySealed = sealed
		return nil
	}
	after := func(ctx context.Context) error {
		if toKey && s.grants != nil {
			return s.grants.Delete(ctx, oauthgrant.Target{Kind: oauthgrant.TargetChannelConnection, ID: id})
		}
		return nil
	}
	return s.change(ctx, id, edit, after)
}

func (s *Service) updateToken(c *Connection, old Connection, deviceKey *string) (toKey bool, err error) {
	if deviceKey != nil {
		if c.Status == StatusSetup {
			return false, &InvalidError{Field: "credential"}
		}
		key := strings.TrimSpace(*deviceKey)
		if key == "" {
			return false, &SecretRequiredError{}
		}
		sealed, err := seal(s.sealer, c, slotDeviceKey, key)
		if err != nil {
			return false, &SecretsUnavailableError{Cause: err}
		}
		c.CredentialKind, c.DeviceKeySealed, c.WebhookEndpointID = CredentialKey, sealed, ""
		return true, nil
	}
	// SECURITY: pins and the base URL come only from Bind and Create, so the grant never serves another address.
	switch {
	case c.BaseURL != old.BaseURL:
		return false, &InvalidError{Field: "base_url"}
	case c.OpenWAOrg != old.OpenWAOrg:
		return false, &InvalidError{Field: "openwa_org"}
	case c.OpenWAProject != old.OpenWAProject:
		return false, &InvalidError{Field: "openwa_project"}
	case c.DeviceID != old.DeviceID:
		return false, &InvalidError{Field: "device_id"}
	}
	return false, nil
}

// SetSecret makes newSecret the primary signing secret; the old one stays as secondary unless dropPrevious.
func (s *Service) SetSecret(ctx context.Context, id uuid.UUID, newSecret string, dropPrevious bool) (*Connection, error) {
	newSecret = strings.TrimSpace(newSecret)
	if newSecret == "" {
		return nil, &SecretRequiredError{}
	}
	return s.change(ctx, id, func(_ context.Context, c *Connection) error {
		if c.CredentialKind == CredentialToken {
			return &InvalidError{Field: "credential"}
		}
		c.SigningSecondarySealed = nil
		if len(c.SigningPrimarySealed) > 0 && !dropPrevious {
			old, err := open(s.sealer, c, slotPrimary, c.SigningPrimarySealed)
			if err != nil {
				return err
			}
			if c.SigningSecondarySealed, err = seal(s.sealer, c, slotSecondary, old); err != nil {
				return &SecretsUnavailableError{Cause: err}
			}
		}
		var err error
		if c.SigningPrimarySealed, err = seal(s.sealer, c, slotPrimary, newSecret); err != nil {
			return &SecretsUnavailableError{Cause: err}
		}
		c.UpdatedAt = time.Now().UTC()
		return nil
	}, nil)
}

// NOTE: one unit of work, so the change and its event commit together or not at all.
func (s *Service) change(
	ctx context.Context, id uuid.UUID, edit func(ctx context.Context, c *Connection) error, after func(ctx context.Context) error,
) (*Connection, error) {
	var out *Connection
	err := s.uow.RunInTx(ctx, func(ctx context.Context) error {
		c, err := s.store.ByID(ctx, id)
		if err != nil {
			return err
		}
		if err := edit(ctx, c); err != nil {
			return err
		}
		if err := s.store.Update(ctx, c); err != nil {
			return err
		}
		if after != nil {
			if err := after(ctx); err != nil {
				return err
			}
		}
		out = c
		return s.publish(ctx, events.ChannelConnectionUpdated, c)
	})
	if err != nil {
		return nil, s.errOrReport(ctx, "channel: update", err)
	}
	return out, nil
}

// Delete removes a connection and its deliveries, detaches its threads, and emits its deleted event.
func (s *Service) Delete(ctx context.Context, id uuid.UUID) error {
	err := s.uow.RunInTx(ctx, func(ctx context.Context) error {
		c, err := s.store.ByID(ctx, id)
		if err != nil {
			return err
		}
		if c.CredentialKind == CredentialToken && s.grants != nil {
			if err := s.grants.Delete(ctx, target(c)); err != nil {
				return err
			}
		}
		if err := s.store.Delete(ctx, id); err != nil {
			return err
		}
		return s.publish(ctx, events.ChannelConnectionDeleted, c)
	})
	return s.errOrReport(ctx, "channel: delete", err)
}

// Resolve finds a connection by public id with no tenant bound, then loads it inside its own tenant.
func (s *Service) Resolve(ctx context.Context, publicID string) (*Connection, error) {
	ref, err := s.store.Resolve(ctx, publicID)
	if err != nil {
		return nil, s.errOrReport(ctx, "channel: resolve", err)
	}
	ctx = tenant.Into(ctx, tenant.Context{OrgID: ref.OrgID, ProjectID: ref.ProjectID})
	return s.Get(ctx, ref.ID)
}

// Open loads an active connection of the bound org with its opened secrets; a disabled one is a *NotFoundError.
func (s *Service) Open(ctx context.Context, id uuid.UUID) (*Connection, Secrets, error) {
	c, err := s.Get(ctx, id)
	if err != nil {
		return nil, Secrets{}, err
	}
	if c.Status != StatusActive {
		return nil, Secrets{}, &NotFoundError{}
	}
	secrets, err := s.OpenSecrets(ctx, c)
	return c, secrets, err
}

// Record stores a verified provider outcome as the connection's last result; the same result within a minute changes nothing.
func (s *Service) Record(ctx context.Context, id uuid.UUID, result string) error {
	return s.store.RecordResult(ctx, id, result, time.Now())
}

// OpenSecrets opens a connection's signing secrets, newest first, and its device key.
func (s *Service) OpenSecrets(ctx context.Context, c *Connection) (Secrets, error) {
	out, err := s.OpenSigning(ctx, c)
	if err != nil {
		return Secrets{}, err
	}
	if out.DeviceKey, err = s.deviceKey(ctx, c); err != nil {
		return Secrets{}, s.errOrReport(ctx, "channel: open secrets", err)
	}
	return out, nil
}

// OpenSigning opens a connection's signing secrets, newest first, and never asks for its credential.
func (s *Service) OpenSigning(ctx context.Context, c *Connection) (Secrets, error) {
	var out Secrets
	if len(c.SigningPrimarySealed) > 0 {
		primary, perr := open(s.sealer, c, slotPrimary, c.SigningPrimarySealed)
		if perr != nil {
			return Secrets{}, s.errOrReport(ctx, "channel: open secrets", perr)
		}
		out.Signing = []string{primary}
	}
	if len(c.SigningSecondarySealed) > 0 {
		secondary, err := open(s.sealer, c, slotSecondary, c.SigningSecondarySealed)
		if err != nil {
			return Secrets{}, s.errOrReport(ctx, "channel: open secrets", err)
		}
		out.Signing = append(out.Signing, secondary)
	}
	return out, nil
}

// GrantView reads a token connection's grant; it is nil for a key connection, and for any row when grants is nil.
func (s *Service) GrantView(ctx context.Context, c *Connection) (*oauthgrant.View, error) {
	if c.CredentialKind != CredentialToken || s.grants == nil {
		return nil, nil
	}
	return s.grants.Find(ctx, target(c))
}

func target(c *Connection) oauthgrant.Target {
	return oauthgrant.Target{Kind: oauthgrant.TargetChannelConnection, ID: c.ID}
}

// SECURITY: the only place a connection's credential is opened; every provider call asks here, each time.
func (s *Service) deviceKey(ctx context.Context, c *Connection) (string, error) {
	if c.CredentialKind != CredentialToken {
		return open(s.sealer, c, slotDeviceKey, c.DeviceKeySealed)
	}
	if s.grants == nil {
		return "", &ReconnectNeededError{Reason: string(oauthgrant.ReasonIssuerChanged)}
	}
	token, err := s.grants.AccessToken(ctx, target(c), APIResource(c.BaseURL))
	if e, ok := errors.AsType[*oauthgrant.ReconnectNeededError](err); ok {
		return "", &ReconnectNeededError{Reason: string(e.Reason), Cause: err}
	}
	if err != nil {
		return "", &TokenUnavailableError{Cause: err}
	}
	return token, nil
}

func (s *Service) publish(ctx context.Context, t events.Type, c *Connection) error {
	if s.publisher == nil {
		return nil
	}
	ctx = tenant.Into(ctx, tenant.Context{OrgID: c.OrgID, ProjectID: c.ProjectID})
	payload := events.ChannelConnectionV1{ID: c.PublicID, Provider: c.Provider, Status: c.ReportedStatus()}
	var err error
	if payload.ProjectID, err = s.refs.ProjectPublicID(ctx, c.ProjectID); err != nil {
		return fmt.Errorf("channel: publish %s: %w", t, err)
	}
	if payload.AgentID, _, err = s.refs.ResourcePublicID(ctx, c.OrgID, c.AgentID); err != nil {
		return fmt.Errorf("channel: publish %s: %w", t, err)
	}
	var data any
	switch t {
	case events.ChannelConnectionCreated:
		data = events.ChannelConnectionCreatedV1(payload)
	case events.ChannelConnectionDeleted:
		data = events.ChannelConnectionDeletedV1(payload)
	default:
		data = events.ChannelConnectionUpdatedV1(payload)
	}
	if err := s.publisher.Enqueue(ctx, t, data); err != nil {
		return fmt.Errorf("channel: publish %s: %w", t, err)
	}
	return nil
}

func (s *Service) errOrReport(ctx context.Context, message string, err error) error {
	if err == nil || IsNotFoundError(err) || IsInvalidError(err) || IsSecretRequiredError(err) || IsReconnectNeededError(err) ||
		IsManagerRequiredError(err) || IsTokenUnavailableError(err) || IsAccountUnknownError(err) {
		return err
	}
	if IsSecretsUnavailableError(err) || IsProviderUnavailableError(err) {
		s.log.ErrorContext(ctx, message, "err", err.Error())
		return err
	}
	if s.unexpected == nil {
		return err
	}
	return s.unexpected(ctx, message, err)
}

const (
	pruneJobName  = "ingest-prune"
	pruneEvery    = time.Hour
	deliveryKeep  = 48 * time.Hour
	pruneDeadline = time.Minute
)

// SchedulerJobs returns the per-tenant job ingest-prune, which drops delivery ids older than 48 h every hour.
func (s *Service) SchedulerJobs() []scheduler.Job {
	return []scheduler.Job{{
		Name: pruneJobName, Scope: scheduler.ScopeTenant,
		Schedule: scheduler.MustEveryInterval(pruneEvery, pruneEvery/10), Timeout: pruneDeadline,
		Run: func(ctx context.Context) error {
			return s.store.PruneDeliveries(ctx, time.Now().Add(-deliveryKeep))
		},
	}}
}
