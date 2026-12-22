package channel_test

import (
	"context"
	"errors"
	"testing"

	"github.com/google/uuid"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"altalune.id/oagent/apperror"
	"altalune.id/oagent/internal/channel"
	"altalune.id/oagent/internal/kernel/authz"
	"altalune.id/oagent/internal/kernel/events"
	"altalune.id/oagent/internal/kernel/session"
	"altalune.id/oagent/internal/kernel/tenant"
	"altalune.id/oagent/internal/oauthgrant"
	"altalune.id/oagent/internal/testutil/fakes"
)

type tokenWorld struct {
	svc       *channel.Service
	store     *fakes.ChannelStore
	grants    *fakes.ChannelGrants
	registrar *fakes.ChannelRegistrar
	pub       *fakes.Publisher
	log       *fakes.CallLog
	reported  []error
	ctx       context.Context
	org       uuid.UUID
	project   uuid.UUID
	agent     uuid.UUID
	user      uuid.UUID
}

func newTokenWorld(t *testing.T) *tokenWorld {
	t.Helper()
	refs := fakes.NewPublicIDs()
	w := &tokenWorld{org: uuid.New(), project: uuid.New(), agent: uuid.New(), user: uuid.New(), pub: &fakes.Publisher{}, log: &fakes.CallLog{}}
	refs.Org(w.org)
	refs.Project(w.project, w.org)
	refs.Resource(w.agent, w.org)
	w.store = &fakes.ChannelStore{Log: w.log}
	w.grants = &fakes.ChannelGrants{Token: "at-1", Log: w.log}
	w.grants.View = &oauthgrant.View{ConnectedBy: w.user}
	w.registrar = &fakes.ChannelRegistrar{Log: w.log}
	reporter := apperror.NewReporter(nil, false).Unexpected
	unexpected := func(ctx context.Context, msg string, err error, args ...any) *apperror.AppError {
		w.reported = append(w.reported, err)
		return reporter(ctx, msg, err, args...)
	}
	w.svc = channel.NewService(w.store, fakes.Transactor{}, refs, unexpected).WithSealer(testSealer(t)).WithPublisher(w.pub).
		WithGrants(w.grants).WithRegistrar(w.registrar).WithAllowPrivateHosts(true)
	w.ctx = tenant.Into(t.Context(), tenant.Context{OrgID: w.org, ProjectID: w.project})
	w.ctx = w.as(w.user)
	return w
}

func tokenInput() channel.Input {
	return channel.Input{BaseURL: "https://wa.example"}
}

func (w *tokenWorld) createToken(t *testing.T) *channel.Connection {
	t.Helper()
	c, err := w.svc.CreateToken(w.ctx, w.project, w.agent, tokenInput())
	require.NoError(t, err)
	return c
}

func (w *tokenWorld) createKey(t *testing.T) *channel.Connection {
	t.Helper()
	c, err := w.svc.Create(w.ctx, w.project, w.agent, input(), "owk_key")
	require.NoError(t, err)
	return c
}

func (w *tokenWorld) finish(c *channel.Connection) oauthgrant.Connection {
	return oauthgrant.Connection{
		OrgID: w.org, ProjectID: w.project, UserID: uuid.New(),
		Target:   oauthgrant.PendingTarget{Kind: oauthgrant.TargetChannelConnection, Ref: c.PublicID},
		Resource: channel.APIResource(c.BaseURL),
	}
}

func TestCreateToken_RefusesPlainHTTP(t *testing.T) {
	w := newTokenWorld(t)
	_, err := w.svc.CreateToken(w.ctx, w.project, w.agent, channel.Input{BaseURL: "http://10.0.0.5:8080"})
	var invalid *channel.InvalidError
	require.ErrorAs(t, err, &invalid)
	assert.Equal(t, "base_url", invalid.Field)

	for _, base := range []string{"http://127.0.0.1:8080", "https://wa.example"} {
		c, err := w.svc.CreateToken(w.ctx, w.project, w.agent, channel.Input{BaseURL: base})
		require.NoError(t, err, base)
		assert.Equal(t, channel.StatusSetup, c.Status)
		assert.Equal(t, channel.CredentialToken, c.CredentialKind)
		assert.Nil(t, c.DeviceKeySealed)
		assert.Empty(t, c.DeviceID)
	}
	assert.Len(t, w.pub.Events(), 2)
	assert.Equal(t, events.ChannelConnectionCreated, w.pub.Events()[0].Type)
}

func TestCreateToken_NeedsGrantsAndRegistrar(t *testing.T) {
	w := newTokenWorld(t)
	plain := channel.NewService(w.store, fakes.Transactor{}, fakes.NewPublicIDs(), nil)
	assert.False(t, plain.TokenConnect())
	_, err := plain.CreateToken(w.ctx, w.project, w.agent, tokenInput())
	var invalid *channel.InvalidError
	require.ErrorAs(t, err, &invalid)
	assert.Equal(t, "credential", invalid.Field)
	assert.True(t, w.svc.TokenConnect())
}

func TestFinish_KeyToToken(t *testing.T) {
	w := newTokenWorld(t)
	c := w.createKey(t)
	before := len(w.pub.Events())

	id, err := w.svc.Finish(w.ctx, w.finish(c))
	require.NoError(t, err)

	assert.Equal(t, c.ID, id)
	got := w.store.Connections[c.ID]
	assert.Equal(t, channel.CredentialToken, got.CredentialKind)
	assert.Nil(t, got.DeviceKeySealed)
	require.Len(t, w.pub.Events(), before+1)
	assert.Equal(t, events.ChannelConnectionUpdated, w.pub.Events()[before].Type)
}

func TestFinish_SetupRowIsReturnedUnchanged(t *testing.T) {
	w := newTokenWorld(t)
	c := w.createToken(t)
	before := len(w.pub.Events())

	id, err := w.svc.Finish(w.ctx, w.finish(c))
	require.NoError(t, err)

	assert.Equal(t, c.ID, id)
	assert.Equal(t, channel.StatusSetup, w.store.Connections[c.ID].Status)
	assert.Len(t, w.pub.Events(), before, "a token row needs no write")
}

func TestFinish_RefusesResourceMismatch(t *testing.T) {
	w := newTokenWorld(t)
	c := w.createToken(t)
	in := w.finish(c)
	in.Resource = "https://other.example/api"

	_, err := w.svc.Finish(w.ctx, in)

	ref, ok := errors.AsType[*oauthgrant.ConnectRefusedError](err)
	require.True(t, ok, "%v", err)
	assert.Equal(t, oauthgrant.RefusedResourceMismatch, ref.Reason)
}

func TestFinish_RefusesUnknownOrForeignTarget(t *testing.T) {
	w := newTokenWorld(t)
	c := w.createToken(t)
	unknown := w.finish(c)
	unknown.Target.Ref = "nope"
	foreign := w.finish(c)
	foreign.ProjectID = uuid.New()

	for name, in := range map[string]oauthgrant.Connection{"unknown": unknown, "foreign project": foreign} {
		_, err := w.svc.Finish(w.ctx, in)
		ref, ok := errors.AsType[*oauthgrant.ConnectRefusedError](err)
		require.True(t, ok, "%s: %v", name, err)
		assert.Equal(t, oauthgrant.RefusedFailed, ref.Reason, name)
	}
}

const (
	wOrg      = "7b2a4c1e-0000-4000-8000-000000000001"
	wProject  = "7b2a4c1e-0000-4000-8000-000000000002"
	wDevice   = "dev_V1StGXR8Z5jdHi6B"
	wDevice2  = "dev_B6iHdjZ5R8XGtS1V"
	wEndpoint = "7b2a4c1e-0000-4000-8000-0000000000e1"
	wHooksURL = "https://oagent.example/ingest/openwa/abc"
)

func (w *tokenWorld) script() {
	w.registrar.OrgList = []channel.ProviderOrg{{ID: wOrg, Slug: "acme", Name: "Acme", Manager: true}}
	w.registrar.ProjectList = []channel.ProviderProject{{ID: wProject, Slug: "main", Name: "Main"}}
	w.registrar.DeviceList = []channel.ProviderDevice{{ID: wDevice, Name: "Phone"}, {ID: wDevice2, Name: "Spare"}}
	w.registrar.Endpoint = channel.Endpoint{ID: wEndpoint, Secret: "whsec_one"}
}

func (w *tokenWorld) bindInput(device string) channel.BindInput {
	return channel.BindInput{OpenWAOrg: wOrg, OpenWAProject: wProject, DeviceID: device, WebhookURL: wHooksURL}
}

func (w *tokenWorld) bound(t *testing.T) *channel.Connection {
	t.Helper()
	w.script()
	c := w.createToken(t)
	got, err := w.svc.Bind(w.ctx, c.ID, w.bindInput(wDevice))
	require.NoError(t, err)
	w.log.Reset()
	return got
}

func (w *tokenWorld) updateInput(c *channel.Connection) channel.Input {
	return channel.Input{BaseURL: c.BaseURL, OpenWAOrg: c.OpenWAOrg, OpenWAProject: c.OpenWAProject, DeviceID: c.DeviceID}
}

func invalidField(t *testing.T, err error) string {
	t.Helper()
	e, ok := errors.AsType[*channel.InvalidError](err)
	require.True(t, ok, "want an invalid error, got %v", err)
	return e.Field
}

func TestBind_StoresPinsEndpointAndSealedSecret(t *testing.T) {
	w := newTokenWorld(t)
	w.script()
	c := w.createToken(t)

	got, err := w.svc.Bind(w.ctx, c.ID, w.bindInput(wDevice))
	require.NoError(t, err)

	assert.Equal(t, channel.StatusActive, got.Status)
	assert.Equal(t, wDevice, got.DeviceID)
	assert.Equal(t, wEndpoint, got.WebhookEndpointID)
	assert.Equal(t, []string{wHooksURL}, w.registrar.RegisterURL)
	assert.Equal(t, "at-1", w.registrar.Tokens[len(w.registrar.Tokens)-1])
	secrets, err := w.svc.OpenSigning(w.ctx, got)
	require.NoError(t, err)
	assert.Equal(t, []string{"whsec_one"}, secrets.Signing)
	assert.NotContains(t, string(got.SigningPrimarySealed), "whsec_one")
}

func TestBind_RefusesUnlistedPins(t *testing.T) {
	for field, mod := range map[string]func(in *channel.BindInput){
		"openwa_org":     func(in *channel.BindInput) { in.OpenWAOrg = "7b2a4c1e-0000-4000-8000-0000000000ff" },
		"openwa_project": func(in *channel.BindInput) { in.OpenWAProject = "7b2a4c1e-0000-4000-8000-0000000000ff" },
		"device_id":      func(in *channel.BindInput) { in.DeviceID = "dev_AAAAAAAAAAAAAAAA" },
	} {
		t.Run(field, func(t *testing.T) {
			w := newTokenWorld(t)
			w.script()
			c := w.createToken(t)
			in := w.bindInput(wDevice)
			mod(&in)
			w.registrar.ProjectList = []channel.ProviderProject{{ID: wProject}}
			_, err := w.svc.Bind(w.ctx, c.ID, in)
			assert.Equal(t, field, invalidField(t, err))
			assert.Empty(t, w.registrar.Registered)
		})
	}
}

func TestBind_RefusesAKeyConnection(t *testing.T) {
	w := newTokenWorld(t)
	w.script()
	c := w.createKey(t)
	_, err := w.svc.Bind(w.ctx, c.ID, w.bindInput(wDevice))
	assert.Equal(t, "credential", invalidField(t, err))
	assert.Empty(t, w.registrar.Registered)
}

func TestBind_CompensatesWhenStoreFails(t *testing.T) {
	w := newTokenWorld(t)
	w.script()
	c := w.createToken(t)
	boom := errors.New("db down")
	w.store.UpdateErr = boom

	_, err := w.svc.Bind(w.ctx, c.ID, w.bindInput(wDevice))

	require.Error(t, err)
	assert.ErrorIs(t, err, boom)
	require.Len(t, w.registrar.Removed, 1)
	assert.Equal(t, fakes.DeletedWebhook{BaseURL: "https://wa.example", Project: wProject, EndpointID: wEndpoint, Token: "at-1"}, w.registrar.Removed[0])
}

func TestBind_ManagerRequired(t *testing.T) {
	w := newTokenWorld(t)
	w.script()
	c := w.createToken(t)
	w.registrar.RegisterErr = &channel.ManagerRequiredError{}

	_, err := w.svc.Bind(w.ctx, c.ID, w.bindInput(wDevice))

	assert.True(t, channel.IsManagerRequiredError(err), "%v", err)
	assert.Equal(t, channel.StatusSetup, w.store.Connections[c.ID].Status)
	assert.Empty(t, w.registrar.Removed)
	assert.Empty(t, w.reported, "an expected error is not reported")
}

func TestBind_OtherDeviceDeletesOldEndpoint(t *testing.T) {
	w := newTokenWorld(t)
	c := w.bound(t)
	w.registrar.Endpoint = channel.Endpoint{ID: "7b2a4c1e-0000-4000-8000-0000000000e2", Secret: "whsec_two"}

	got, err := w.svc.Bind(w.ctx, c.ID, w.bindInput(wDevice2))
	require.NoError(t, err)

	calls := w.log.Calls()
	del := slicesIndex(calls, "registrar.DeleteWebhook")
	reg := slicesIndex(calls, "registrar.RegisterWebhook")
	require.GreaterOrEqual(t, del, 0)
	assert.Less(t, del, reg, "the old endpoint goes before the new one is made: %v", calls)
	assert.Equal(t, fakes.DeletedWebhook{BaseURL: "https://wa.example", Project: wProject, EndpointID: wEndpoint, Token: "at-1"}, w.registrar.Removed[0])
	assert.Equal(t, wDevice2, got.DeviceID)
	assert.Equal(t, "7b2a4c1e-0000-4000-8000-0000000000e2", got.WebhookEndpointID)
}

func TestBind_SamePinsReconnectDeletesNothing(t *testing.T) {
	w := newTokenWorld(t)
	c := w.bound(t)

	_, err := w.svc.Bind(w.ctx, c.ID, w.bindInput(wDevice))
	require.NoError(t, err)

	assert.Empty(t, w.registrar.Removed)
	assert.Len(t, w.registrar.Registered, 2)
}

func slicesIndex(s []string, v string) int {
	for i := range s {
		if s[i] == v {
			return i
		}
	}
	return -1
}

func TestPicker_AccountUnknown(t *testing.T) {
	w := newTokenWorld(t)
	w.script()
	c := w.createToken(t)
	w.registrar.ListErr = &channel.KeyRefusedError{}

	_, err := w.svc.Orgs(w.ctx, c.ID)
	assert.True(t, channel.IsAccountUnknownError(err), "%v", err)
	_, err = w.svc.Projects(w.ctx, c.ID, wOrg)
	assert.True(t, channel.IsAccountUnknownError(err), "%v", err)
	_, err = w.svc.Devices(w.ctx, c.ID, wProject)
	assert.True(t, channel.IsAccountUnknownError(err), "%v", err)
	_, err = w.svc.Bind(w.ctx, c.ID, w.bindInput(wDevice))
	assert.True(t, channel.IsAccountUnknownError(err), "%v", err)
	assert.Empty(t, w.reported)
}

func TestPicker_UsesGrantAfterFinish(t *testing.T) {
	w := newTokenWorld(t)
	w.script()
	c := w.createToken(t)

	id, err := w.svc.Finish(w.ctx, w.finish(c))
	require.NoError(t, err)
	assert.Zero(t, w.grants.TokenCalls, "Finish never asks for a token")

	orgs, err := w.svc.Orgs(w.ctx, id)
	require.NoError(t, err)
	assert.Equal(t, w.registrar.OrgList, orgs)
	assert.Equal(t, []oauthgrant.Target{{Kind: oauthgrant.TargetChannelConnection, ID: c.ID}}, w.grants.Targets)
	assert.Equal(t, []string{"https://wa.example/api"}, w.grants.Resources)
	assert.Equal(t, []string{"at-1"}, w.registrar.Tokens)
}

func TestPicker_RefusesAKeyConnection(t *testing.T) {
	w := newTokenWorld(t)
	c := w.createKey(t)
	_, err := w.svc.Orgs(w.ctx, c.ID)
	assert.Equal(t, "credential", invalidField(t, err))
	assert.Zero(t, w.grants.TokenCalls)
}

func TestUpdate_TokenRowWithoutURLOrDeviceChangeKeepsTheGrant(t *testing.T) {
	w := newTokenWorld(t)
	c := w.bound(t)
	in := w.updateInput(c)
	in.ReplyFailure = "sorry"

	got, err := w.svc.Update(w.ctx, c.ID, in, nil)
	require.NoError(t, err)

	assert.Empty(t, w.grants.Reasons)
	assert.Equal(t, wEndpoint, got.WebhookEndpointID)
}

func TestUpdate_TokenToKey(t *testing.T) {
	w := newTokenWorld(t)
	c := w.bound(t)
	key := "owk_new"

	got, err := w.svc.Update(w.ctx, c.ID, w.updateInput(c), &key)
	require.NoError(t, err)

	assert.Equal(t, channel.CredentialKey, got.CredentialKind)
	assert.NotEmpty(t, got.DeviceKeySealed)
	assert.Empty(t, got.WebhookEndpointID)
	secrets, err := w.svc.OpenSecrets(w.ctx, got)
	require.NoError(t, err)
	assert.Equal(t, "owk_new", secrets.DeviceKey)
	assert.Equal(t, []string{"store.ByID", "store.Update", "grants.Delete"}, w.log.Calls()[:3])
	assert.Equal(t, []oauthgrant.Target{{Kind: oauthgrant.TargetChannelConnection, ID: c.ID}}, w.grants.Deleted)
}

func TestUpdate_TokenToKeyGrantDeleteFailureFails(t *testing.T) {
	w := newTokenWorld(t)
	c := w.bound(t)
	key := "owk_new"
	w.grants.DeleteErr = errors.New("grant store down")
	before := len(w.pub.Events())

	_, err := w.svc.Update(w.ctx, c.ID, w.updateInput(c), &key)

	require.Error(t, err)
	assert.Len(t, w.pub.Events(), before, "no updated event is published")
}

func TestUpdate_SetupRowCannotBecomeAKeyRow(t *testing.T) {
	w := newTokenWorld(t)
	c := w.createToken(t)
	key := "owk_new"
	_, err := w.svc.Update(w.ctx, c.ID, channel.Input{BaseURL: c.BaseURL}, &key)
	assert.Equal(t, "credential", invalidField(t, err))
	assert.Empty(t, w.grants.Deleted)
}

func TestSetSecret_RefusedOnToken(t *testing.T) {
	w := newTokenWorld(t)
	c := w.bound(t)
	_, err := w.svc.SetSecret(w.ctx, c.ID, "whsec_x", false)
	assert.Equal(t, "credential", invalidField(t, err))
}

func TestDelete_TokenDeletesGrantFirst(t *testing.T) {
	w := newTokenWorld(t)
	c := w.bound(t)

	require.NoError(t, w.svc.Delete(w.ctx, c.ID))

	assert.Equal(t, []string{"store.ByID", "grants.Delete", "store.Delete"}, w.log.Calls())
}

func TestDelete_GrantDeleteFailureKeepsRow(t *testing.T) {
	w := newTokenWorld(t)
	c := w.bound(t)
	w.grants.DeleteErr = errors.New("grant store down")

	require.Error(t, w.svc.Delete(w.ctx, c.ID))

	assert.NotContains(t, w.log.Calls(), "store.Delete")
	assert.Contains(t, w.store.Connections, c.ID)
}

func TestDelete_KeyConnectionTouchesNoGrant(t *testing.T) {
	w := newTokenWorld(t)
	c := w.createKey(t)
	require.NoError(t, w.svc.Delete(w.ctx, c.ID))
	assert.Empty(t, w.grants.Deleted)
}

func (w *tokenWorld) as(user uuid.UUID) context.Context {
	return session.PrincipalInto(w.ctx, session.Principal{Source: session.SourceLocal, UserID: user, ActiveOrgID: w.org, Scopes: []string{"*"}})
}

func (w *tokenWorld) asOther() context.Context {
	return w.as(uuid.New())
}

func TestPickers_RefuseAnotherMembersGrant(t *testing.T) {
	w := newTokenWorld(t)
	w.script()
	c := w.createToken(t)
	other := w.asOther()

	_, err := w.svc.Orgs(other, c.ID)
	assert.True(t, authz.IsForbiddenError(err), "orgs: %v", err)
	_, err = w.svc.Projects(other, c.ID, wOrg)
	assert.True(t, authz.IsForbiddenError(err), "projects: %v", err)
	_, err = w.svc.Devices(other, c.ID, wProject)
	assert.True(t, authz.IsForbiddenError(err), "devices: %v", err)
	assert.Zero(t, w.grants.TokenCalls, "no token is opened for another member")

	_, err = w.svc.Orgs(w.ctx, c.ID)
	require.NoError(t, err, "the connector is allowed")
}

func TestBind_RefusesAnotherMembersGrant(t *testing.T) {
	w := newTokenWorld(t)
	w.script()
	c := w.createToken(t)

	_, err := w.svc.Bind(w.asOther(), c.ID, w.bindInput(wDevice))

	assert.True(t, authz.IsForbiddenError(err), "%v", err)
	assert.Empty(t, w.registrar.Registered)
	assert.Zero(t, w.grants.TokenCalls)

	_, err = w.svc.Bind(w.ctx, c.ID, w.bindInput(wDevice))
	require.NoError(t, err, "the connector is allowed")
}

func TestPickers_RefuseAMissingGrant(t *testing.T) {
	w := newTokenWorld(t)
	c := w.createToken(t)
	w.grants.View = nil

	_, err := w.svc.Orgs(w.ctx, c.ID)
	assert.True(t, authz.IsForbiddenError(err), "%v", err)
}

func TestUpdateToken_RefusesPinEdits(t *testing.T) {
	for field, mod := range map[string]func(in *channel.Input){
		"openwa_org":     func(in *channel.Input) { in.OpenWAOrg = "7b2a4c1e-0000-4000-8000-0000000000ff" },
		"openwa_project": func(in *channel.Input) { in.OpenWAProject = "7b2a4c1e-0000-4000-8000-0000000000ff" },
		"device_id":      func(in *channel.Input) { in.DeviceID = wDevice2 },
		"base_url":       func(in *channel.Input) { in.BaseURL = "https://wa2.example" },
	} {
		t.Run(field, func(t *testing.T) {
			w := newTokenWorld(t)
			c := w.bound(t)
			in := w.updateInput(c)
			mod(&in)

			_, err := w.svc.Update(w.ctx, c.ID, in, nil)

			assert.Equal(t, field, invalidField(t, err))
			assert.Empty(t, w.grants.Reasons)
			assert.Equal(t, c.DeviceID, w.store.Connections[c.ID].DeviceID)
		})
	}
}

func TestBind_FailedChangeKeepsAReusedEndpoint(t *testing.T) {
	w := newTokenWorld(t)
	c := w.bound(t)
	w.store.UpdateErr = errors.New("db down")

	_, err := w.svc.Bind(w.ctx, c.ID, w.bindInput(wDevice))

	require.Error(t, err)
	assert.Empty(t, w.registrar.Removed, "the row still points at the endpoint")
}
