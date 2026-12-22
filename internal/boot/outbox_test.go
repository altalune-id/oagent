package boot

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync/atomic"
	"testing"

	"github.com/google/uuid"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"altalune.id/oagent/apperror"
	"altalune.id/oagent/config"
	"altalune.id/oagent/httpclient"
	"altalune.id/oagent/internal/kernel/db"
	"altalune.id/oagent/internal/kernel/outbox"
	"altalune.id/oagent/internal/kernel/tenant"
	"altalune.id/oagent/internal/oauthgrant"
	"altalune.id/oagent/internal/org"
	"altalune.id/oagent/internal/testutil/fakes"
	"altalune.id/oagent/internal/webhook"
	"altalune.id/oagent/sealer"
)

func testUnexpected() apperror.UnexpectedFunc { return apperror.NewReporter(nil, false).Unexpected }

func TestOutboxTenantsEach(t *testing.T) {
	o := &org.Org{ID: uuid.New(), Slug: "acme", Name: "Acme"}
	svc := org.NewService(&fakes.OrgStore{Orgs: []*org.Org{o}}, fakes.Transactor{}, testUnexpected())

	var seen uuid.UUID
	err := outboxTenants{orgs: svc}.Each(context.Background(), func(ctx context.Context, _ string) error {
		tc, ferr := tenant.From(ctx)
		require.NoError(t, ferr)
		seen = tc.OrgID
		return nil
	})
	require.NoError(t, err)
	assert.Equal(t, o.ID, seen)
}

func TestOutboxTenantsListError(t *testing.T) {
	svc := org.NewService(&fakes.OrgStore{Err: errors.New("boom")}, fakes.Transactor{}, testUnexpected())
	err := outboxTenants{orgs: svc}.Each(context.Background(), func(context.Context, string) error { return nil })
	assert.Error(t, err)
}

func TestOutboxTenantsFnError(t *testing.T) {
	o := &org.Org{ID: uuid.New()}
	svc := org.NewService(&fakes.OrgStore{Orgs: []*org.Org{o}}, fakes.Transactor{}, testUnexpected())
	err := outboxTenants{orgs: svc}.Each(context.Background(), func(context.Context, string) error { return errors.New("boom") })
	assert.Error(t, err)
}

func TestOutboxTenantsStopsWhenCancelled(t *testing.T) {
	a, b := &org.Org{ID: uuid.New()}, &org.Org{ID: uuid.New()}
	svc := org.NewService(&fakes.OrgStore{Orgs: []*org.Org{a, b}}, fakes.Transactor{}, testUnexpected())
	ctx, cancel := context.WithCancel(context.Background())
	calls := 0
	err := outboxTenants{orgs: svc}.Each(ctx, func(ctx context.Context, _ string) error {
		calls++
		cancel()
		return ctx.Err()
	})
	require.ErrorIs(t, err, context.Canceled)
	assert.Equal(t, 1, calls)
}

func TestBuildOutboxWorker(t *testing.T) {
	svcs := &Services{
		Outbox:       outbox.NewStore(db.Pool{}, "public", ""),
		WebhookStore: webhook.NewStore(db.Pool{}, "public", ""),
		Sealer:       sealer.Disabled(),
		Orgs:         org.NewService(&fakes.OrgStore{}, fakes.Transactor{}, testUnexpected()),
	}
	w := buildOutboxWorker(svcs, config.Config{}, nil)
	require.NotNil(t, w)
	assert.Equal(t, outbox.WorkerName, w.Name())
}

type notifyingStore struct{ wake func() }

func (n *notifyingStore) OnEnqueue(fn func()) { n.wake = fn }

func TestWakeOnEnqueue(t *testing.T) {
	n := &notifyingStore{}
	woke := false
	wakeOnEnqueue(n, func() { woke = true })
	require.NotNil(t, n.wake)
	n.wake()
	assert.True(t, woke)
	assert.NotPanics(t, func() { wakeOnEnqueue(struct{}{}, func() {}) })
}

func webhookTestConfig(env config.Env, mode config.Mode, allowPrivate bool) config.Config {
	return config.Config{Env: env, Mode: mode, Outbox: config.OutboxConfig{AllowPrivateHosts: allowPrivate}}
}

func TestWebhookClientDoesNotFollowRedirects(t *testing.T) {
	var hits atomic.Int32
	target := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		hits.Add(1)
		w.WriteHeader(http.StatusOK)
	}))
	defer target.Close()
	redirector := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		http.Redirect(w, r, target.URL, http.StatusFound)
	}))
	defer redirector.Close()

	client := webhookClient(webhookTestConfig(config.EnvDevelopment, config.ModeSelfhosted, false))
	resp, err := client.Post(redirector.URL, "application/json", strings.NewReader(`{}`))
	require.NoError(t, err)
	_ = resp.Body.Close()

	assert.Equal(t, http.StatusFound, resp.StatusCode)
	assert.Zero(t, hits.Load(), "the redirect target must never be reached")
}

func TestWebhookClientPrivateHosts(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) { w.WriteHeader(http.StatusOK) }))
	defer srv.Close()

	for name, tc := range map[string]struct {
		cfg     config.Config
		allowed bool
	}{
		"development selfhosted":         {cfg: webhookTestConfig(config.EnvDevelopment, config.ModeSelfhosted, false), allowed: true},
		"development cloud":              {cfg: webhookTestConfig(config.EnvDevelopment, config.ModeCloud, false), allowed: true},
		"production cloud":               {cfg: webhookTestConfig(config.EnvProduction, config.ModeCloud, false), allowed: false},
		"production selfhosted":          {cfg: webhookTestConfig(config.EnvProduction, config.ModeSelfhosted, false), allowed: false},
		"production selfhosted opted in": {cfg: webhookTestConfig(config.EnvProduction, config.ModeSelfhosted, true), allowed: true},
	} {
		t.Run(name, func(t *testing.T) {
			resp, err := webhookClient(tc.cfg).Post(srv.URL, "application/json", strings.NewReader(`{}`))
			if !tc.allowed {
				require.Error(t, err)
				assert.True(t, httpclient.IsPrivateAddressError(err), "want a dial-time refusal, got %v", err)
				return
			}
			require.NoError(t, err)
			_ = resp.Body.Close()
			assert.Equal(t, http.StatusOK, resp.StatusCode)
		})
	}
}

type recordedDeliveries struct{ got []outbox.Entry }

func (r *recordedDeliveries) Deliver(_ context.Context, e outbox.Entry) error {
	r.got = append(r.got, e)
	return nil
}

func TestOutboxRouter_RoutesRevokes(t *testing.T) {
	hook, grants := &recordedDeliveries{}, &recordedDeliveries{}
	r := outboxRouter{webhook: hook, grants: grants, log: nil}

	require.NoError(t, r.Deliver(context.Background(), outbox.Entry{Target: oauthgrant.RevokeTarget}))
	require.NoError(t, r.Deliver(context.Background(), outbox.Entry{Target: uuid.NewString()}))

	assert.Len(t, grants.got, 1)
	assert.Equal(t, oauthgrant.RevokeTarget, grants.got[0].Target)
	assert.Len(t, hook.got, 1)
}

func TestOutboxRouter_NilGrantsDropsRevokes(t *testing.T) {
	hook := &recordedDeliveries{}
	r := outboxRouter{webhook: hook}
	require.NoError(t, r.Deliver(context.Background(), outbox.Entry{Target: oauthgrant.RevokeTarget}))
	assert.Empty(t, hook.got, "a revoke never reaches the webhook deliverer")
}
