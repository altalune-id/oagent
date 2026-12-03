package boot

import (
	"context"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/redis/go-redis/v9"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"altalune.id/oagent/config"
	"altalune.id/oagent/gen/go/org/v1/orgv1connect"
	"altalune.id/oagent/internal/apikey"
	"altalune.id/oagent/internal/kernel/db"
	"altalune.id/oagent/internal/kernel/ratelimit"
	"altalune.id/oagent/internal/kernel/ratelimit/memory"
	ratelimitredis "altalune.id/oagent/internal/kernel/ratelimit/redis"
	"altalune.id/oagent/internal/kernel/session"
	"altalune.id/oagent/internal/kernel/tokens"
	"altalune.id/oagent/internal/org"
	"altalune.id/oagent/internal/testutil/fakes"
)

func TestBuildLimiters_AuthOnWithMemory(t *testing.T) {
	for _, driver := range []config.RateLimitDriver{"", config.RateLimitDriverMemory} {
		cfg := config.Config{RateLimit: config.RateLimitConfig{Driver: driver, MaxKeys: 7, Auth: config.RateLimitGroupConfig{Enabled: true}}}
		l, err := buildLimiters(cfg, nil, testLogger())
		require.NoError(t, err)
		m, ok := l.auth.(*memory.Store)
		require.True(t, ok, "got %T", l.auth)
		assert.Same(t, m, l.janitor, "the janitor sweeps the same store")
	}
}

func TestBuildLimiters_DataPlaneGroup(t *testing.T) {
	off, err := buildLimiters(config.Config{RateLimit: config.RateLimitConfig{MaxKeys: 7}}, nil, testLogger())
	require.NoError(t, err)
	assert.Equal(t, ratelimit.Disabled(), off.dataPlane, "off limits nothing")
	assert.NotNil(t, off.shared, "the run cap still counts")

	cfg := config.Config{RateLimit: config.RateLimitConfig{MaxKeys: 7, DataPlane: config.DataPlaneLimitConfig{Enabled: true}}}
	on, err := buildLimiters(cfg, nil, testLogger())
	require.NoError(t, err)
	assert.Same(t, on.shared, on.dataPlane, "the group counts in the shared store")
	assert.Equal(t, ratelimit.Disabled(), on.auth, "each group has its own switch")
}

func TestBuildLimiters_IngestGroup(t *testing.T) {
	off, err := buildLimiters(config.Config{RateLimit: config.RateLimitConfig{MaxKeys: 7}}, nil, testLogger())
	require.NoError(t, err)
	assert.Equal(t, ratelimit.Disabled(), off.ingest, "off limits nothing")
	on, err := buildLimiters(config.Config{RateLimit: config.RateLimitConfig{MaxKeys: 7, Ingest: config.IngestLimitConfig{Enabled: true}}}, nil, testLogger())
	require.NoError(t, err)
	assert.Same(t, on.shared, on.ingest, "the group counts in the shared store")
	assert.Equal(t, ratelimit.Disabled(), on.dataPlane, "each group has its own switch")
}

func TestBuildLimiters_UnknownDriver(t *testing.T) {
	cfg := config.Config{RateLimit: config.RateLimitConfig{Driver: "pigeon", Auth: config.RateLimitGroupConfig{Enabled: true}}}
	_, err := buildLimiters(cfg, nil, testLogger())
	assert.ErrorContains(t, err, "rateLimit.driver")
}

func TestBuildLimiters_AuthOnWithRedis(t *testing.T) {
	cfg := redisFeatureConfig()
	client := redis.NewClient(&redis.Options{Addr: "127.0.0.1:1"})
	t.Cleanup(func() { _ = client.Close() })
	l, err := buildLimiters(cfg, client, testLogger())
	require.NoError(t, err)
	assert.IsType(t, &ratelimitredis.Store{}, l.auth)
	assert.Nil(t, l.janitor, "redis keys expire by themselves")
}

func TestBuildLimiters_RedisWithoutConnection(t *testing.T) {
	_, err := buildLimiters(redisFeatureConfig(), nil, testLogger())
	assert.ErrorContains(t, err, "redis")
}

func TestBoot_RateLimitOnRedis(t *testing.T) {
	restoreSeams(t)
	calls, _ := stubRedis(t)
	poolDB, _ := newDB(t)
	setupTelemetry = stubTelemetry(nil, nil)
	openPool = func(context.Context, config.PostgresConfig, *slog.Logger) (db.Pool, error) {
		return db.Pool{W: poolDB, R: poolDB}, nil
	}

	app, err := Boot(context.Background(), redisFeatureConfig(), testLogger())
	require.NoError(t, err)
	assert.Equal(t, 1, *calls, "one shared connection")
	assert.IsType(t, &ratelimitredis.Store{}, app.Services.AuthLimiter)
	assert.Contains(t, workerNames(app), "redis-health")
	assert.NotContains(t, workerNames(app), "ratelimit.janitor")
	assert.Len(t, app.Supervisor.Workers(), 6) // the default five + redis-health
	require.NoError(t, app.Close(context.Background()))
}

func TestBoot_RateLimitAuthEnabled(t *testing.T) {
	restoreSeams(t)
	poolDB, _ := newDB(t)
	setupTelemetry = stubTelemetry(nil, nil)
	openPool = func(context.Context, config.PostgresConfig, *slog.Logger) (db.Pool, error) {
		return db.Pool{W: poolDB, R: poolDB}, nil
	}

	app, err := Boot(context.Background(), config.Config{
		Postgres:  config.PostgresConfig{DSN: "x"},
		RateLimit: config.RateLimitConfig{Driver: config.RateLimitDriverMemory, MaxKeys: 10, Auth: config.RateLimitGroupConfig{Enabled: true}},
	}, testLogger())
	require.NoError(t, err)
	assert.Contains(t, workerNames(app), "ratelimit.janitor")
	assert.Len(t, app.Supervisor.Workers(), 6) // the default five + ratelimit.janitor
	assert.IsType(t, &memory.Store{}, app.Services.AuthLimiter)
	require.NoError(t, app.Close(context.Background()))
}

func TestBoot_RateLimitDriverError(t *testing.T) {
	restoreSeams(t)
	poolDB, _ := newDB(t)
	setupTelemetry = stubTelemetry(nil, nil)
	openPool = func(context.Context, config.PostgresConfig, *slog.Logger) (db.Pool, error) {
		return db.Pool{W: poolDB, R: poolDB}, nil
	}
	_, err := Boot(context.Background(), config.Config{
		Postgres:  config.PostgresConfig{DSN: "x"},
		RateLimit: config.RateLimitConfig{Driver: "pigeon", Auth: config.RateLimitGroupConfig{Enabled: true}},
	}, testLogger())
	assert.ErrorContains(t, err, "rateLimit.driver")
}

func TestAuthLimits(t *testing.T) {
	l := authLimits(config.Config{}, &Services{AuthLimiter: ratelimit.Disabled()})
	assert.Equal(t, ratelimit.Disabled(), l.Limiter)
	assert.Zero(t, l.TrustedProxyHops)

	m := memory.New(1)
	l = authLimits(config.Config{HTTP: config.HTTPConfig{TrustedProxyHops: 2, ClientIPHeader: "X-Real-Ip"}}, &Services{AuthLimiter: m})
	assert.Same(t, m, l.Limiter)
	assert.Equal(t, 2, l.TrustedProxyHops)
	assert.Equal(t, "X-Real-Ip", l.ClientIPHeader)
}

func TestBuildLimiters_RunCapIsAlwaysCounted(t *testing.T) {
	lims, err := buildLimiters(config.Config{}, nil, testLogger())
	require.NoError(t, err)
	assert.NotNil(t, lims.shared, "the run rate cap counts even with every other group off")
	assert.Equal(t, ratelimit.Disabled(), lims.auth, "auth limits stay off")
	assert.NotNil(t, lims.janitor, "the in-process store gets its janitor")
}

func TestBuildLimiters_APIGroup(t *testing.T) {
	off, err := buildLimiters(config.Config{RateLimit: config.RateLimitConfig{MaxKeys: 7}}, nil, testLogger())
	require.NoError(t, err)
	assert.Nil(t, off.api, "off limits nothing")
	on, err := buildLimiters(config.Config{RateLimit: config.RateLimitConfig{MaxKeys: 7, API: config.RateLimitGroupConfig{Enabled: true}}}, nil, testLogger())
	require.NoError(t, err)
	assert.Same(t, on.shared, on.api, "the group counts in the shared store")
	assert.Equal(t, ratelimit.Disabled(), on.auth, "each group has its own switch")
}

func TestGuardCredentials_ForgedFloodOnMCPIsRefusedBeforeAuthentication(t *testing.T) {
	cfg := config.Config{RateLimit: config.RateLimitConfig{MaxKeys: 100, API: config.RateLimitGroupConfig{Enabled: true}}}
	lims, err := buildLimiters(cfg, nil, testLogger())
	require.NoError(t, err)
	svcs := &Services{Orgs: org.NewService(&fakes.OrgStore{}, fakes.Transactor{}, nil), KeyScheme: apikey.NewScheme(""), KeyAuthn: &apikey.Authenticator{}, APILimiter: lims.api}
	h := guardCredentials(buildMCPHandler(buildMCPServer(config.MCPConfig{Enabled: true}, svcs, nil), svcs, tokens.Resource{}, nil), cfg, lims, mcpLimitedCode, nil)

	burst := apiFailedCredentialRule().Burst
	for i := range burst + 5 {
		req := httptest.NewRequest(http.MethodPost, "/mcp", nil)
		req.Header.Set("Authorization", "Token forged")
		rec := httptest.NewRecorder()
		h.ServeHTTP(rec, req)
		if i < burst {
			require.Equal(t, http.StatusUnauthorized, rec.Code, "call %d", i+1)
			continue
		}
		require.Equal(t, http.StatusTooManyRequests, rec.Code, "call %d", i+1)
	}
}

func TestGuardCredentials_ClientIPHeaderKeysEachClient(t *testing.T) {
	cfg := config.Config{
		HTTP:      config.HTTPConfig{ClientIPHeader: "X-Real-Ip"},
		RateLimit: config.RateLimitConfig{MaxKeys: 100, API: config.RateLimitGroupConfig{Enabled: true}},
	}
	lims, err := buildLimiters(cfg, nil, testLogger())
	require.NoError(t, err)
	failing := http.HandlerFunc(func(_ http.ResponseWriter, r *http.Request) { ratelimit.NoteFailedCredential(r.Context()) })
	h := guardCredentials(failing, cfg, lims, apiLimitedCode, nil)
	send := func(ip string) int {
		r := httptest.NewRequest(http.MethodPost, "/api/x", nil)
		r.Header.Set("Authorization", "Bearer forged")
		r.Header.Set("X-Real-Ip", ip)
		w := httptest.NewRecorder()
		h.ServeHTTP(w, r)
		return w.Code
	}
	for range apiFailedCredentialRule().Burst {
		require.Equal(t, http.StatusOK, send("203.0.113.9"))
	}
	assert.Equal(t, http.StatusTooManyRequests, send("203.0.113.9"), "one client spends its own bucket")
	assert.Equal(t, http.StatusOK, send("198.51.100.7"), "another client behind the same edge keeps its bucket")
}

func TestGuardCredentials_OffPassesThrough(t *testing.T) {
	next := http.HandlerFunc(func(http.ResponseWriter, *http.Request) {})
	h := guardCredentials(next, config.Config{}, limiters{}, mcpLimitedCode, nil)
	assert.NotNil(t, h)
	assert.Nil(t, guardCredentials(nil, config.Config{}, limiters{api: memory.New(1)}, mcpLimitedCode, nil), "an unmounted surface stays unmounted")
}

func TestGuardCredentials_APIPathsWithoutAuthenticationSpendNothing(t *testing.T) {
	cfg := config.Config{
		RateLimit: config.RateLimitConfig{MaxKeys: 100, API: config.RateLimitGroupConfig{Enabled: true}},
		API:       config.APIConfig{OpenAPI: config.OpenAPIConfig{Enabled: true}},
	}
	lims, err := buildLimiters(cfg, nil, testLogger())
	require.NoError(t, err)
	svcs := &Services{Orgs: org.NewService(&fakes.OrgStore{}, fakes.Transactor{}, nil), KeyScheme: apikey.NewScheme(""), KeyAuthn: &apikey.Authenticator{}, APILimiter: lims.api}
	h := guardCredentials(buildAPIHandler(svcs, nil, cfg.API, "", testLogger()), cfg, lims, apiLimitedCode, nil)
	send := func(method, path, authorization string) int {
		req := httptest.NewRequest(method, path, strings.NewReader("{}"))
		req.AddCookie(&http.Cookie{Name: session.CookieName, Value: "signed-in"})
		if authorization != "" {
			req.Header.Set("Authorization", authorization)
		}
		req.Header.Set("Content-Type", "application/json")
		rec := httptest.NewRecorder()
		h.ServeHTTP(rec, req)
		return rec.Code
	}

	burst := apiFailedCredentialRule().Burst
	for i := range burst + 5 {
		require.NotEqual(t, http.StatusTooManyRequests, send(http.MethodGet, "/api/docs", ""), "docs call %d", i+1)
		require.NotEqual(t, http.StatusTooManyRequests, send(http.MethodGet, "/api/nope", ""), "unknown path call %d", i+1)
	}

	for i := range burst + 5 {
		code := send(http.MethodPost, "/api"+orgv1connect.OrgServiceGetOrgProcedure, "Token forged")
		if i < burst {
			require.NotEqual(t, http.StatusTooManyRequests, code, "call %d", i+1)
			continue
		}
		require.Equal(t, http.StatusTooManyRequests, code, "call %d", i+1)
	}
}
