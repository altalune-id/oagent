package dataplane_test

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"io"
	"log/slog"
	"maps"
	"net/http"
	"net/http/httptest"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"altalune.id/oagent/apperror"
	"altalune.id/oagent/internal/dataplane"
	"altalune.id/oagent/internal/kernel/ratelimit"
	"altalune.id/oagent/internal/kernel/ratelimit/memory"
	"altalune.id/oagent/internal/kernel/tenant"
	"altalune.id/oagent/internal/run"
	"altalune.id/oagent/internal/testutil/fakes"
	"altalune.id/oagent/internal/widget"
	"altalune.id/oagent/scope"
)

const (
	siteOrigin = "https://shop.example.com"
	mintKey    = "oak_mint"
)

type widgetPlane struct {
	*plane
	ws      *fakes.WidgetStore
	widgets *widget.Service
	w       *widget.Widget
	logs    *syncBuffer
}

type syncBuffer struct {
	mu  sync.Mutex
	buf bytes.Buffer
}

func (b *syncBuffer) Write(p []byte) (int, error) {
	b.mu.Lock()
	defer b.mu.Unlock()
	return b.buf.Write(p)
}

func (b *syncBuffer) String() string {
	b.mu.Lock()
	defer b.mu.Unlock()
	return b.buf.String()
}

type costed struct{}

func (c costed) Resolve(context.Context, string) (widget.AgentRef, bool, error) {
	return widget.AgentRef{}, false, nil
}
func (c costed) PublicID(context.Context, uuid.UUID) (string, error)       { return "AGENTpub", nil }
func (c costed) CostLimit(context.Context, uuid.UUID) (bool, int32, error) { return true, 10, nil }

func newWidgetPlane(t *testing.T, edit func(*widget.Settings), opts ...func(*dataplane.Deps)) *widgetPlane {
	t.Helper()
	wp := &widgetPlane{ws: &fakes.WidgetStore{}, logs: &syncBuffer{}}
	wp.widgets = widget.NewService(wp.ws, fakes.Transactor{}, apperror.NewReporter(nil, false).Unexpected).
		WithAgents(costed{}).WithSigningSecret("a state secret that is long enough to be a real one")
	all := append([]func(*dataplane.Deps){func(d *dataplane.Deps) {
		d.Widgets = wp.widgets
		d.WidgetLimits = dataplane.Limits{Limiter: memory.New(1000)}
		d.Log = slog.New(slog.NewJSONHandler(wp.logs, &slog.HandlerOptions{Level: slog.LevelDebug}))
	}}, opts...)
	wp.plane = newPlane(t, 4, all...)
	// NOTE: an anonymous visitor's run needs a cost cap, and a cap needs prices.
	v := wp.agents.Versions[wp.version]
	v.MaxCostCents = 10
	for _, m := range wp.providers.Models[v.ProviderID] {
		m.Prices = &run.Prices{Input: new(int64(1)), Output: new(int64(1))}
		wp.providers.Models[v.ProviderID]["gpt-4o"] = m
	}
	wp.store.EndUsersOf = func(v run.VisitorIdentity) []uuid.UUID { return wp.eu.matching(wp.project, v) }
	limit := int32(100)
	s := widget.Settings{
		Name: "Secret admin name", Enabled: true, AllowAnonymous: true, AllowSigned: true,
		AllowedOrigins: []string{siteOrigin}, DailyRunCap: &limit,
	}
	if edit != nil {
		edit(&s)
	}
	w, err := wp.widgets.Create(tenant.WithOrg(context.Background(), wp.org), widget.AgentRef{ID: wp.agent, OrgID: wp.org, ProjectID: wp.project}, s)
	require.NoError(t, err)
	wp.w = w
	return wp
}

func (e *endUsers) matching(project uuid.UUID, v run.VisitorIdentity) []uuid.UUID {
	e.mu.Lock()
	defer e.mu.Unlock()
	var out []uuid.UUID
	want := endUserKey(project, dataplane.Actor{Kind: v.Kind, Value: v.Value})
	for k, id := range e.ids {
		if k == want || (v.Prefix && strings.HasPrefix(k, want)) {
			out = append(out, id)
		}
	}
	return out
}

type reply struct {
	status int
	header http.Header
	body   []byte
}

func (wp *widgetPlane) do(t *testing.T, method, path, payload string, headers ...string) reply {
	t.Helper()
	req, err := http.NewRequestWithContext(context.Background(), method, wp.srv.URL+path, strings.NewReader(payload))
	require.NoError(t, err)
	for i := 0; i+1 < len(headers); i += 2 {
		req.Header.Add(headers[i], headers[i+1])
	}
	resp, err := wp.srv.Client().Do(req)
	require.NoError(t, err)
	defer resp.Body.Close()
	body, err := io.ReadAll(resp.Body)
	require.NoError(t, err)
	return reply{status: resp.StatusCode, header: resp.Header, body: body}
}

func (wp *widgetPlane) route(rest string) string { return "/api/v1/widget/" + wp.w.PublicID + rest }

type sessionReply struct {
	Token     string `json:"token"`
	ExpiresIn int    `json:"expires_in"`
	Visitor   string `json:"visitor"`
	Epoch     *int32 `json:"epoch"`
	Identity  string `json:"identity"`
}

func decodeSession(t *testing.T, r reply) sessionReply {
	t.Helper()
	require.Equal(t, http.StatusOK, r.status, "%s", r.body)
	var s sessionReply
	require.NoError(t, json.Unmarshal(r.body, &s))
	require.NotEmpty(t, s.Token)
	return s
}

func (wp *widgetPlane) session(t *testing.T, payload string) sessionReply {
	t.Helper()
	return decodeSession(t, wp.do(t, http.MethodPost, wp.route("/sessions"), payload, "Origin", siteOrigin))
}

func (wp *widgetPlane) signed(t *testing.T, user string) sessionReply {
	t.Helper()
	ref, err := wp.widgets.Resolve(context.Background(), wp.w.PublicID)
	require.NoError(t, err)
	g, err := wp.widgets.IssueSigned(context.Background(), ref, user)
	require.NoError(t, err)
	return sessionReply{Token: g.Token}
}

func (wp *widgetPlane) as(t *testing.T, s sessionReply, method, rest, payload string) reply {
	t.Helper()
	return wp.do(t, method, wp.route(rest), payload, "Authorization", "Bearer "+s.Token)
}

func (wp *widgetPlane) reply(stream []byte) {
	wp.rt.Replies = append(wp.rt.Replies, fakes.RuntimeReply{Stream: stream})
}

func (wp *widgetPlane) say(t *testing.T, s sessionReply, thread, text string) reply {
	t.Helper()
	wp.reply(runtimeStream(t, "plain_reply"))
	return wp.as(t, s, http.MethodPost, "/runs", body(thread, text))
}

func codeOf(t *testing.T, r reply) apperror.Code {
	t.Helper()
	var e struct {
		Code apperror.Code `json:"code"`
	}
	require.NoError(t, json.Unmarshal(r.body, &e), "%s", r.body)
	return e.Code
}

func (wp *widgetPlane) runIDs() []string {
	var out []string
	for _, r := range wp.store.AllRuns() {
		out = append(out, r.PublicID)
	}
	return out
}

func TestWidget_AnAnonymousVisitorRunsTheAgent(t *testing.T) {
	wp := newWidgetPlane(t, nil)
	s := wp.session(t, `{"actor":"cart-9"}`)
	assert.Equal(t, 900, s.ExpiresIn)

	got := wp.say(t, s, "main", "hello")
	require.Equal(t, http.StatusOK, got.status, "%s", got.body)
	assert.Contains(t, string(got.body), "RUN_FINISHED")

	th, err := wp.store.Thread(tenant.WithOrg(context.Background(), wp.org), firstThread(wp.plane))
	require.NoError(t, err)
	assert.Equal(t, run.ThreadKindWidget, th.Kind)
	assert.Equal(t, wp.w.ID, th.WidgetID)
	require.NotNil(t, wp.store.Quota, "an anonymous post spends the daily cap")
	assert.Equal(t, run.RunQuota{WidgetID: wp.w.ID, Cap: 100}, *wp.store.Quota)

	history := wp.as(t, s, http.MethodGet, "/threads/main/messages", "")
	assert.Equal(t, http.StatusOK, history.status)
	assert.Contains(t, string(history.body), "hello")
}

func TestWidget_ASignedUserSpendsNoDailyCap(t *testing.T) {
	wp := newWidgetPlane(t, nil)
	got := wp.say(t, wp.signed(t, "customer-7"), "main", "hello")
	require.Equal(t, http.StatusOK, got.status, "%s", got.body)
	assert.Nil(t, wp.store.Quota)
}

func TestWidget_DailyCapIs429(t *testing.T) {
	wp := newWidgetPlane(t, nil)
	wp.store.DailyCapped = true
	got := wp.say(t, wp.session(t, `{}`), "main", "hello")
	assert.Equal(t, http.StatusTooManyRequests, got.status)
	assert.Equal(t, apperror.CodeWidgetDailyCap, codeOf(t, got))
	assert.Equal(t, "3600", got.header.Get("Retry-After"))
}

func TestWidget_AnonymousPostsSpendOnlyTheirShareOfTheProjectRate(t *testing.T) {
	wp := newWidgetPlane(t, nil, func(d *dataplane.Deps) { d.Rate = run.RateCap{Limiter: memory.New(100), PerMinute: 2} })
	s := wp.session(t, `{}`)

	assert.Equal(t, http.StatusOK, wp.say(t, s, "a", "one").status)
	second := wp.say(t, s, "b", "two")
	assert.Equal(t, http.StatusTooManyRequests, second.status, "%s", second.body)
	assert.Equal(t, http.StatusOK, wp.say(t, wp.signed(t, "customer-7"), "c", "three").status, "a signed user still has the rest")
}

func TestWidget_VisitorsAreSeparate(t *testing.T) {
	wp := newWidgetPlane(t, nil)
	alice, bob := wp.session(t, `{"actor":"same"}`), wp.session(t, `{"actor":"same"}`)
	require.Equal(t, http.StatusOK, wp.say(t, alice, "main", "alices words").status)
	aliceRun := wp.runIDs()[0]

	for name, got := range map[string]reply{
		"run":      wp.as(t, bob, http.MethodGet, "/runs/"+aliceRun, ""),
		"cancel":   wp.as(t, bob, http.MethodPost, "/runs/"+aliceRun+"/cancel", ""),
		"messages": wp.as(t, bob, http.MethodGet, "/threads/main/messages", ""),
	} {
		assert.Equal(t, http.StatusNotFound, got.status, "%s: %s", name, got.body)
	}
	require.Equal(t, http.StatusOK, wp.say(t, bob, "main", "bobs words").status, "the same thread id is another chat")
	got := wp.as(t, bob, http.MethodGet, "/threads/main/messages", "")
	assert.NotContains(t, string(got.body), "alices words")
	assert.Equal(t, http.StatusNotFound, wp.as(t, wp.signed(t, "same"), http.MethodGet, "/runs/"+aliceRun, "").status)
}

func TestWidget_NoDoorReachesAnothersRuns(t *testing.T) {
	wp := newWidgetPlane(t, nil)
	s := wp.signed(t, "alice")
	require.Equal(t, http.StatusOK, wp.say(t, s, "main", "from the widget").status)
	widgetRun := wp.runIDs()[0]

	wp.reply(runtimeStream(t, "plain_reply"))
	api := wp.post(t, projectKey, "AGENTpub", body("main", "from the api"), "Oagent-User", "alice")
	require.Equal(t, http.StatusOK, api.StatusCode)
	var apiRun string
	for _, id := range wp.runIDs() {
		if id != widgetRun {
			apiRun = id
		}
	}
	require.NotEmpty(t, apiRun)

	keyed := wp.do(t, http.MethodGet, "/api/v1/agents/AGENTpub/runs/"+widgetRun, "", "Authorization", "Bearer "+projectKey, "Oagent-User", "alice")
	assert.Equal(t, http.StatusNotFound, keyed.status, "an API key reads no widget run: %s", keyed.body)
	cancel := wp.do(t, http.MethodPost, "/api/v1/agents/AGENTpub/runs/"+widgetRun+"/cancel", "", "Authorization", "Bearer "+projectKey, "Oagent-User", "alice")
	assert.Equal(t, http.StatusNotFound, cancel.status)
	got := wp.as(t, s, http.MethodGet, "/runs/"+apiRun, "")
	assert.Equal(t, http.StatusNotFound, got.status, "a widget token reads no API run: %s", got.body)
	msgs := wp.as(t, s, http.MethodGet, "/threads/main/messages", "")
	assert.NotContains(t, string(msgs.body), "from the api")
}

func TestWidget_AnotherWidgetsThreadIsNotFound(t *testing.T) {
	wp := newWidgetPlane(t, nil)
	s := wp.signed(t, "alice")
	require.Equal(t, http.StatusOK, wp.say(t, s, "main", "hello").status)
	id := wp.runIDs()[0]
	require.Equal(t, http.StatusOK, wp.as(t, s, http.MethodGet, "/runs/"+id, "").status)

	wp.store.Widgets[firstThread(wp.plane)] = uuid.New()

	assert.Equal(t, http.StatusNotFound, wp.as(t, s, http.MethodGet, "/runs/"+id, "").status)
	assert.Equal(t, http.StatusNotFound, wp.as(t, s, http.MethodPost, "/runs/"+id+"/cancel", "").status)
	assert.Equal(t, http.StatusNotFound, wp.as(t, s, http.MethodGet, "/threads/main/messages", "").status)
}

func TestWidget_TheTokenIsTheOnlyCredential(t *testing.T) {
	wp := newWidgetPlane(t, nil)
	other := newWidgetPlane(t, nil)
	foreign := other.signed(t, "alice")
	for name, auth := range map[string]string{
		"none": "", "an api key": "Bearer " + projectKey, "another widget's token": "Bearer " + foreign.Token,
		"a visitor secret": "Bearer " + wp.session(t, `{}`).Visitor,
	} {
		got := wp.do(t, http.MethodPost, wp.route("/runs"), body("main", "hi"), "Authorization", auth)
		assert.Equal(t, http.StatusUnauthorized, got.status, "%s: %s", name, got.body)
	}
	s := wp.signed(t, "alice")
	got := wp.do(t, http.MethodPost, "/api/v1/agents/AGENTpub/runs", body("main", "hi"), "Authorization", "Bearer "+s.Token)
	assert.Equal(t, http.StatusUnauthorized, got.status, "a widget token is no API key")
	threads, users := wp.written()
	assert.Zero(t, threads+users)
}

func TestWidget_APreviewSpendsNoCapAndRunsWhileOff(t *testing.T) {
	wp := newWidgetPlane(t, func(s *widget.Settings) { s.Enabled, s.AllowedOrigins = false, nil })
	g, err := wp.widgets.IssuePreview(tenant.WithOrg(context.Background(), wp.org), wp.w.ID, "memberPublicId0000001")
	require.NoError(t, err)

	got := wp.say(t, sessionReply{Token: g.Token}, "main", "hello")

	require.Equal(t, http.StatusOK, got.status, "%s", got.body)
	assert.Nil(t, wp.store.Quota)
	th, err := wp.store.Thread(tenant.WithOrg(context.Background(), wp.org), firstThread(wp.plane))
	require.NoError(t, err)
	assert.Equal(t, run.ThreadKindWidget, th.Kind)
	assert.Equal(t, run.VisitorPreview, wp.store.Visitors[th.ID])
}

func TestWidget_AnUnpublishedAgentRunsNothing(t *testing.T) {
	wp := newWidgetPlane(t, nil, func(d *dataplane.Deps) {
		a := d.Agents.(agents)
		ref := a["AGENTpub"]
		ref.Draft = true
		a["AGENTpub"] = ref
	})
	got := wp.say(t, wp.session(t, `{}`), "main", "hello")
	assert.Equal(t, apperror.CodeAgentNeedsRepublish, codeOf(t, got))
}

func TestWidgetToken_ReachesOnlyItsOwnAgent(t *testing.T) {
	wp := newWidgetPlane(t, nil, func(d *dataplane.Deps) {
		k := d.Keys.(keys)
		mint := k[orgKey]
		mint.Scopes = []string{scope.WidgetMint}
		k[mintKey] = mint
		foreignOrg := mint
		foreignOrg.ActiveOrgID = uuid.New()
		k["oak_mint_org"] = foreignOrg
		foreignProject := mint
		foreignProject.AllProjects, foreignProject.ProjectIDs = false, []uuid.UUID{uuid.New()}
		k["oak_mint_project"] = foreignProject
		foreignAgent := mint
		foreignAgent.ResourceIDs = []uuid.UUID{uuid.New()}
		k["oak_mint_agent"] = foreignAgent
		personal := mint
		personal.OwnerID = uuid.New()
		k["oak_mint_personal"] = personal
	})
	mint := func(key, id, user string) reply {
		return wp.do(t, http.MethodPost, "/api/v1/widget-tokens", `{"widget":"`+id+`","user":"`+user+`"}`, "Authorization", "Bearer "+key)
	}
	unknown := mint(mintKey, "abcdefghijklmnopqrstu", "customer-7")
	require.Equal(t, http.StatusNotFound, unknown.status)
	for _, key := range []string{"oak_mint_org", "oak_mint_project", "oak_mint_agent"} {
		got := mint(key, wp.w.PublicID, "customer-7")
		assert.Equal(t, http.StatusNotFound, got.status, key)
		assert.Equal(t, codeOf(t, unknown), codeOf(t, got), key)
	}
	for _, key := range []string{"oak_mint_personal", projectKey} {
		assert.Equal(t, http.StatusForbidden, mint(key, wp.w.PublicID, "customer-7").status, key)
	}
	assert.Equal(t, http.StatusUnauthorized, mint("oak_nope", wp.w.PublicID, "customer-7").status)
	assert.Equal(t, http.StatusBadRequest, mint(mintKey, wp.w.PublicID, "person:abc").status)

	s := decodeSession(t, mint(mintKey, wp.w.PublicID, "customer-7"))
	var keysOfToken map[string]json.RawMessage
	require.NoError(t, json.Unmarshal(mint(mintKey, wp.w.PublicID, "customer-7").body, &keysOfToken))
	assert.ElementsMatch(t, []string{"token", "expires_in"}, slices.Collect(maps.Keys(keysOfToken)))
	assert.Empty(t, s.Visitor)
	assert.Equal(t, 900, s.ExpiresIn)
	assert.Equal(t, http.StatusOK, wp.say(t, s, "main", "hi").status)
}

func TestWidget_CORSOnEveryWidgetAnswerAndNowhereElse(t *testing.T) {
	wp := newWidgetPlane(t, nil)
	for name, got := range map[string]reply{
		"config":        wp.do(t, http.MethodGet, wp.route("/config"), ""),
		"session":       wp.do(t, http.MethodPost, wp.route("/sessions"), `{}`, "Origin", siteOrigin),
		"refused":       wp.do(t, http.MethodPost, wp.route("/sessions"), `{}`, "Origin", "https://evil.example"),
		"no token":      wp.do(t, http.MethodGet, wp.route("/runs/x"), ""),
		"who am i":      wp.do(t, http.MethodGet, wp.route("/session"), ""),
		"unknown path":  wp.do(t, http.MethodGet, wp.route("/nothing"), ""),
		"wrong method":  wp.do(t, http.MethodDelete, wp.route("/config"), ""),
		"logout":        wp.do(t, http.MethodPost, wp.route("/logout"), `{}`),
		"unknown key":   wp.do(t, http.MethodGet, "/api/v1/widget/abcdefghijklmnopqrstu/config", ""),
		"prefix itself": wp.do(t, http.MethodGet, "/api/v1/widget/", ""),
	} {
		assert.Equal(t, "*", got.header.Get("Access-Control-Allow-Origin"), name)
		assert.Equal(t, "Retry-After, X-Request-Id", got.header.Get("Access-Control-Expose-Headers"), name)
		assert.Empty(t, got.header.Get("Access-Control-Allow-Credentials"), name)
	}
	for name, got := range map[string]reply{
		"runs":      wp.do(t, http.MethodPost, "/api/v1/agents/AGENTpub/runs", `{}`, "Origin", siteOrigin),
		"preflight": wp.do(t, http.MethodOptions, "/api/v1/agents/AGENTpub/runs", "", "Origin", siteOrigin),
		"tokens":    wp.do(t, http.MethodPost, "/api/v1/widget-tokens", `{}`, "Origin", siteOrigin),
	} {
		assert.Empty(t, got.header.Get("Access-Control-Allow-Origin"), name)
		assert.Empty(t, got.header.Get("Access-Control-Allow-Methods"), name)
	}
}

type untouchable struct{ dataplane.Widgets }

func TestWidget_PreflightTouchesNothing(t *testing.T) {
	wp := newWidgetPlane(t, nil, func(d *dataplane.Deps) {
		d.Widgets = untouchable{}
		d.WidgetLimits = dataplane.Limits{Limiter: refuseAll{}}
	})
	got := wp.do(t, http.MethodOptions, wp.route("/runs"), "", "Origin", "https://anywhere.example",
		"Access-Control-Request-Method", "POST")
	assert.Equal(t, http.StatusNoContent, got.status)
	assert.Equal(t, "*", got.header.Get("Access-Control-Allow-Origin"))
	assert.Equal(t, "Authorization, Content-Type, Idempotency-Key", got.header.Get("Access-Control-Allow-Headers"))
	assert.Equal(t, "GET, POST", got.header.Get("Access-Control-Allow-Methods"))
}

func TestWidgetConfig_HoldsOnlyPublicFields(t *testing.T) {
	wp := newWidgetPlane(t, nil)
	got := wp.do(t, http.MethodGet, wp.route("/config"), "")
	require.Equal(t, http.StatusOK, got.status, "%s", got.body)
	var out map[string]json.RawMessage
	require.NoError(t, json.Unmarshal(got.body, &out))
	for k := range out {
		assert.Contains(t, []string{"enabled", "anonymous", "signed", "config"}, k)
	}
	for _, secret := range []string{siteOrigin, "Secret admin name", "daily_run_cap", "allowed_origins", "100", wp.agent.String(), wp.org.String()} {
		assert.NotContains(t, string(got.body), secret)
	}
	assert.Equal(t, "public, max-age=60", got.header.Get("Cache-Control"))
	etag := got.header.Get("ETag")
	require.NotEmpty(t, etag)
	again := wp.do(t, http.MethodGet, wp.route("/config"), "", "If-None-Match", etag)
	assert.Equal(t, http.StatusNotModified, again.status)
	assert.Empty(t, again.body)
}

func TestWidgetConfig_ASwitchedOffWidgetSaysOnlyThat(t *testing.T) {
	wp := newWidgetPlane(t, func(s *widget.Settings) { s.Enabled = false })
	got := wp.do(t, http.MethodGet, wp.route("/config"), "")
	require.Equal(t, http.StatusOK, got.status)
	assert.JSONEq(t, `{"enabled":false}`, string(got.body))
}

func TestWidgetSession_RateLimitsByAddressBeforeAnyRead(t *testing.T) {
	wp := newWidgetPlane(t, nil)
	var last reply
	for i := range widget.Limits().SessionIP.Burst + 1 {
		last = wp.do(t, http.MethodPost, wp.route("/sessions"), `{}`, "Origin", siteOrigin,
			"X-Forwarded-For", "203.0.113."+string(rune('0'+i%10)), "X-Real-Ip", "198.51.100."+string(rune('0'+i%10)))
	}
	assert.Equal(t, http.StatusTooManyRequests, last.status, "an untrusted header buys no new bucket: %s", last.body)
	assert.NotEmpty(t, last.header.Get("Retry-After"))
}

func TestWidgetSession_RateLimitsOneVisitor(t *testing.T) {
	wp := newWidgetPlane(t, nil, func(d *dataplane.Deps) {
		d.WidgetLimits = dataplane.Limits{Limiter: memory.New(1000), ClientIPHeader: "X-Real-Ip"}
	})
	visitor := wp.session(t, `{}`).Visitor
	var last reply
	for i := range widget.Limits().SessionSecret.Burst + 1 {
		last = wp.do(t, http.MethodPost, wp.route("/sessions"), `{"visitor":"`+visitor+`"}`, "Origin", siteOrigin,
			"X-Real-Ip", "198.51.100."+string(rune('0'+i%10)))
	}
	assert.Equal(t, http.StatusTooManyRequests, last.status, "%s", last.body)
}

func TestWidgetSession_RefusesSeveralOrigins(t *testing.T) {
	wp := newWidgetPlane(t, nil)
	got := wp.do(t, http.MethodPost, wp.route("/sessions"), `{}`, "Origin", siteOrigin, "Origin", "https://evil.example")
	assert.Equal(t, http.StatusNotFound, got.status)
}

func TestWidgetSession_RefusesABadBody(t *testing.T) {
	wp := newWidgetPlane(t, nil)
	for _, payload := range []string{`{`, `{"kind":"signed"}`, `{}{}`} {
		got := wp.do(t, http.MethodPost, wp.route("/sessions"), payload, "Origin", siteOrigin)
		assert.Equal(t, http.StatusBadRequest, got.status, "%s", payload)
	}
	big := wp.do(t, http.MethodPost, wp.route("/sessions"), `{"actor":"`+strings.Repeat("a", 5000)+`"}`, "Origin", siteOrigin)
	assert.Equal(t, http.StatusRequestEntityTooLarge, big.status)
}

func TestWidgetLogout_WorksWithAnExpiredTokenAndCancelsRuns(t *testing.T) {
	wp := newWidgetPlane(t, nil)
	s := wp.session(t, `{"actor":"cart"}`)
	require.Equal(t, http.StatusOK, wp.say(t, s, "main", "hello").status)
	open := wp.park(t)

	got := wp.do(t, http.MethodPost, wp.route("/logout"), `{"visitor":"`+s.Visitor+`"}`, "Authorization", "Bearer wst_expired.token")

	require.Equal(t, http.StatusNoContent, got.status, "%s", got.body)
	assert.Equal(t, 1, wp.ws.Revocations())
	ended, err := wp.store.RunByID(tenant.WithOrg(context.Background(), wp.org), open)
	require.NoError(t, err)
	assert.Equal(t, run.StatusCancelled, ended.Status)
	after := wp.as(t, s, http.MethodGet, "/threads/main/messages", "")
	assert.Equal(t, http.StatusUnauthorized, after.status, "the live token of a revoked visitor")
	again := wp.do(t, http.MethodPost, wp.route("/sessions"), `{"visitor":"`+s.Visitor+`"}`, "Origin", siteOrigin)
	assert.Equal(t, http.StatusUnauthorized, again.status)
}

// NOTE: park marks the only run interrupted, so it is still open at logout.
func (wp *widgetPlane) park(t *testing.T) uuid.UUID {
	t.Helper()
	runs := wp.store.AllRuns()
	require.NotEmpty(t, runs)
	wp.store.Runs[runs[0].ID].Status = run.StatusInterrupted
	wp.store.Runs[runs[0].ID].EndedAt = nil
	return runs[0].ID
}

func TestWidgetLogout_UnknownSecretStoresNothing(t *testing.T) {
	wp := newWidgetPlane(t, nil)
	got := wp.do(t, http.MethodPost, wp.route("/logout"), `{"visitor":"wvs_`+strings.Repeat("A", 43)+`"}`)
	assert.Equal(t, http.StatusNoContent, got.status, "%s", got.body)
	assert.Zero(t, wp.ws.Revocations())
	assert.Equal(t, http.StatusUnauthorized, wp.do(t, http.MethodPost, wp.route("/logout"), `{}`).status)
}

func TestWidget_NoSecretReachesALog(t *testing.T) {
	wp := newWidgetPlane(t, nil)
	s := wp.session(t, `{"actor":"actor-canary"}`)
	require.Equal(t, http.StatusOK, wp.say(t, s, "main", "hello").status)
	wp.store.Err = assert.AnError
	wp.as(t, s, http.MethodGet, "/threads/main/messages", "")
	wp.do(t, http.MethodPost, wp.route("/logout"), `{"visitor":"`+s.Visitor+`"}`)
	wp.do(t, http.MethodPost, wp.route("/sessions"), `{"visitor":"`+s.Visitor+`","actor":"actor-canary"}`, "Origin", "https://evil.example")

	for _, secret := range []string{s.Token, s.Visitor, "actor-canary"} {
		assert.NotContains(t, wp.logs.String(), secret)
	}
}

func TestWidgetLogout_CancelsARunStartedWhileItRevoked(t *testing.T) {
	wp := newWidgetPlane(t, nil)
	s := wp.session(t, `{}`)
	require.Equal(t, http.StatusOK, wp.say(t, s, "main", "hello").status)
	list, calls := wp.store.EndUsersOf, 0
	var late uuid.UUID
	wp.store.EndUsersOf = func(v run.VisitorIdentity) []uuid.UUID {
		if calls++; calls == 2 {
			late = wp.park(t)
		}
		return list(v)
	}

	got := wp.do(t, http.MethodPost, wp.route("/logout"), `{"visitor":"`+s.Visitor+`"}`)

	require.Equal(t, http.StatusNoContent, got.status, "%s", got.body)
	require.NotEqual(t, uuid.Nil, late, "the runs are listed again after the revocation")
	ended, err := wp.store.RunByID(tenant.WithOrg(context.Background(), wp.org), late)
	require.NoError(t, err)
	assert.Equal(t, run.StatusCancelled, ended.Status)
}

type recorder struct {
	mu     sync.Mutex
	rules  []string
	keys   []string
	refuse string
}

func (l *recorder) Allow(_ context.Context, key string, r ratelimit.Rule) (ratelimit.Result, error) {
	l.mu.Lock()
	defer l.mu.Unlock()
	l.rules, l.keys = append(l.rules, r.Name), append(l.keys, key)
	return ratelimit.Result{Allowed: r.Name != l.refuse, RetryAfter: time.Minute}, nil
}

func (l *recorder) Reset(context.Context, string) error { return nil }

func (l *recorder) take() []string {
	l.mu.Lock()
	defer l.mu.Unlock()
	out := l.rules
	l.rules = nil
	return out
}

func TestWidget_EveryRouteIsLimitedByAddressThenWidgetThenVisitor(t *testing.T) {
	rec := &recorder{}
	wp := newWidgetPlane(t, nil, func(d *dataplane.Deps) { d.WidgetLimits = dataplane.Limits{Limiter: rec} })
	s := wp.session(t, `{"actor":"actor-canary"}`)
	assert.Equal(t, []string{"widget-session-ip", "widget-session"}, rec.take())
	wp.do(t, http.MethodGet, wp.route("/config"), "")
	assert.Equal(t, []string{"widget-config-ip", "widget-config"}, rec.take())
	wp.as(t, s, http.MethodGet, "/runs/x", "")
	assert.Equal(t, []string{"widget-run-ip", "widget-run-visitor", "widget-run"}, rec.take())
	wp.do(t, http.MethodPost, wp.route("/sessions"), `{"visitor":"`+s.Visitor+`","actor":"actor-canary"}`, "Origin", siteOrigin)
	assert.Equal(t, []string{"widget-session-ip", "widget-session", "widget-session-visitor"}, rec.take())
	wp.do(t, http.MethodPost, wp.route("/logout"), `{}`)
	assert.Equal(t, []string{"widget-logout-ip"}, rec.take())
	wp.as(t, s, http.MethodGet, "/session", "")
	assert.Equal(t, []string{"widget-run-ip", "widget-run-visitor", "widget-run"}, rec.take())
	for _, key := range rec.keys {
		for _, secret := range []string{s.Token, s.Visitor, "actor-canary"} {
			assert.NotContains(t, key, secret)
		}
	}
}

func TestWidget_ARefusedLimitReadsNothing(t *testing.T) {
	for rule, route := range map[string]string{
		"widget-config-ip": "/config", "widget-config": "/config",
		"widget-session-ip": "/sessions", "widget-session": "/sessions",
		"widget-logout-ip": "/logout", "widget-run-ip": "/runs",
	} {
		t.Run(rule, func(t *testing.T) {
			wp := newWidgetPlane(t, nil, func(d *dataplane.Deps) {
				d.Widgets, d.WidgetLimits = untouchable{}, dataplane.Limits{Limiter: &recorder{refuse: rule}}
			})
			method := http.MethodPost
			if route == "/config" {
				method = http.MethodGet
			}
			got := wp.do(t, method, wp.route(route), `{}`, "Origin", siteOrigin)
			assert.Equal(t, http.StatusTooManyRequests, got.status, "%s", got.body)
			assert.Equal(t, "60", got.header.Get("Retry-After"))
		})
	}
	for _, rule := range []string{"widget-run", "widget-run-visitor"} {
		t.Run(rule, func(t *testing.T) {
			rec := &recorder{}
			wp := newWidgetPlane(t, nil, func(d *dataplane.Deps) { d.WidgetLimits = dataplane.Limits{Limiter: rec} })
			s := wp.session(t, `{}`)
			rec.refuse = rule
			got := wp.say(t, s, "main", "hello")
			assert.Equal(t, http.StatusTooManyRequests, got.status, "%s", got.body)
			threads, _ := wp.written()
			assert.Zero(t, threads)
		})
	}
}

func TestWidget_AMadeUpIDLeavesOnlyAShortLimiterKey(t *testing.T) {
	rec := &recorder{}
	wp := newWidgetPlane(t, nil, func(d *dataplane.Deps) { d.WidgetLimits = dataplane.Limits{Limiter: rec} })
	long := "/api/v1/widget/" + strings.Repeat("x", 500_000)

	wp.do(t, http.MethodGet, long+"/config", "")
	wp.do(t, http.MethodPost, long+"/sessions", `{}`, "Origin", siteOrigin)
	wp.do(t, http.MethodPost, long+"/logout", `{}`)

	require.NotEmpty(t, rec.keys)
	for _, key := range rec.keys {
		assert.Less(t, len(key), 200)
	}
}

func TestWidget_AVisitorOverTheirLimitLeavesTheWidgetsAlone(t *testing.T) {
	rec := &recorder{}
	wp := newWidgetPlane(t, nil, func(d *dataplane.Deps) { d.WidgetLimits = dataplane.Limits{Limiter: rec} })
	s := wp.session(t, `{}`)
	rec.take()
	rec.refuse = "widget-run-visitor"

	got := wp.as(t, s, http.MethodGet, "/runs/x", "")

	assert.Equal(t, http.StatusTooManyRequests, got.status)
	assert.NotContains(t, rec.take(), "widget-run", "the widget's own count is not spent")
}

func (wp *widgetPlane) logout(t *testing.T, secret, token string) reply {
	t.Helper()
	headers := []string{}
	if token != "" {
		headers = []string{"Authorization", "Bearer " + token}
	}
	return wp.do(t, http.MethodPost, wp.route("/logout"), `{"visitor":"`+secret+`"}`, headers...)
}

func (wp *widgetPlane) status(t *testing.T, runID uuid.UUID) run.Status {
	t.Helper()
	r, err := wp.store.RunByID(tenant.WithOrg(context.Background(), wp.org), runID)
	require.NoError(t, err)
	return r.Status
}

func TestWidgetLogout_AnUnknownWidgetAnswersAsAKnownOne(t *testing.T) {
	wp := newWidgetPlane(t, nil)
	for _, key := range []string{"abcdefghijklmnopqrstu", "nope"} {
		got := wp.do(t, http.MethodPost, "/api/v1/widget/"+key+"/logout", `{"visitor":"wvs_`+strings.Repeat("A", 43)+`"}`)
		assert.Equal(t, http.StatusNoContent, got.status, "%s: %s", key, got.body)
	}
	assert.Zero(t, wp.ws.Revocations())
}

func TestWidgetLogout_AnUnusedSecretLaterOpensOnlyItsOwnEmptyChat(t *testing.T) {
	wp := newWidgetPlane(t, nil)
	other := wp.session(t, `{}`)
	require.Equal(t, http.StatusOK, wp.say(t, other, "main", "somebody elses words").status)
	s := wp.session(t, `{}`)
	require.Equal(t, http.StatusNoContent, wp.logout(t, s.Visitor, "").status)
	require.Zero(t, wp.ws.Revocations())

	again := wp.session(t, `{"visitor":"`+s.Visitor+`"}`)

	assert.Equal(t, http.StatusNotFound, wp.as(t, again, http.MethodGet, "/threads/main/messages", "").status)
	require.Equal(t, http.StatusOK, wp.say(t, again, "main", "my words").status)
	got := wp.as(t, again, http.MethodGet, "/threads/main/messages", "")
	assert.Contains(t, string(got.body), "my words")
	assert.NotContains(t, string(got.body), "somebody elses words")
}

func TestWidgetLogout_LeavesAnotherVisitorsSecretAlone(t *testing.T) {
	wp := newWidgetPlane(t, nil)
	mine, theirs := wp.session(t, `{}`), wp.session(t, `{}`)
	require.Equal(t, http.StatusOK, wp.say(t, theirs, "main", "theirs").status)
	open := wp.park(t)

	require.Equal(t, http.StatusNoContent, wp.logout(t, theirs.Visitor, mine.Token).status)

	assert.Equal(t, 1, wp.ws.Revocations())
	assert.Equal(t, http.StatusUnauthorized, wp.as(t, mine, http.MethodGet, "/threads/main/messages", "").status)
	assert.Equal(t, http.StatusOK, wp.as(t, theirs, http.MethodGet, "/threads/main/messages", "").status)
	assert.Equal(t, run.StatusInterrupted, wp.status(t, open))
}

func TestWidgetLogout_AChatThatAppearsBetweenReadsIsRevoked(t *testing.T) {
	wp := newWidgetPlane(t, nil)
	s := wp.session(t, `{}`)
	require.Equal(t, http.StatusOK, wp.say(t, s, "main", "hello").status)
	open := wp.park(t)
	list, calls := wp.store.EndUsersOf, 0
	wp.store.EndUsersOf = func(v run.VisitorIdentity) []uuid.UUID {
		if calls++; calls == 1 {
			return nil
		}
		return list(v)
	}

	require.Equal(t, http.StatusNoContent, wp.logout(t, s.Visitor, "").status)

	assert.Equal(t, 1, wp.ws.Revocations())
	assert.Equal(t, run.StatusCancelled, wp.status(t, open))
}

type flakyCanceller struct {
	next  dataplane.Canceller
	calls int
}

func (c *flakyCanceller) Cancel(ctx context.Context, id uuid.UUID) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	if c.calls++; c.calls == 1 {
		return errors.New("cancel failed")
	}
	return c.next.Cancel(ctx, id)
}

func TestWidgetLogout_OneFailedCancelDoesNotStopTheRest(t *testing.T) {
	flaky := &flakyCanceller{}
	wp := newWidgetPlane(t, nil, func(d *dataplane.Deps) {
		flaky.next, d.Canceller = d.Canceller, flaky
	})
	s := wp.session(t, `{}`)
	require.Equal(t, http.StatusOK, wp.say(t, s, "one", "hello").status)
	require.Equal(t, http.StatusOK, wp.say(t, s, "two", "hello").status)
	for _, r := range wp.store.AllRuns() {
		wp.store.Runs[r.ID].Status, wp.store.Runs[r.ID].EndedAt = run.StatusInterrupted, nil
	}

	got := wp.logout(t, s.Visitor, "")

	assert.Equal(t, http.StatusInternalServerError, got.status, "%s", got.body)
	assert.Equal(t, 2, flaky.calls)
	assert.Equal(t, 1, wp.ws.Revocations())
}

type abortingWidgets struct {
	dataplane.Widgets
	abort context.CancelFunc
}

func (a *abortingWidgets) Departing(ctx context.Context, key, token, secret string) (*widget.Departing, error) {
	out, err := a.Widgets.Departing(ctx, key, token, secret)
	if a.abort != nil {
		a.abort()
	}
	return out, err
}

func (a *abortingWidgets) Revoke(ctx context.Context, d widget.Departing) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	return a.Widgets.Revoke(ctx, d)
}

func TestWidgetLogout_FinishesWhenTheBrowserLeaves(t *testing.T) {
	aborting := &abortingWidgets{}
	flaky := &flakyCanceller{calls: 1}
	wp := newWidgetPlane(t, nil, func(d *dataplane.Deps) {
		aborting.Widgets, d.Widgets = d.Widgets, aborting
		flaky.next, d.Canceller = d.Canceller, flaky
	})
	s := wp.session(t, `{}`)
	require.Equal(t, http.StatusOK, wp.say(t, s, "main", "hello").status)
	open := wp.park(t)
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	aborting.abort = cancel
	mux := http.NewServeMux()
	wp.handler.Register(mux, "")

	mux.ServeHTTP(httptest.NewRecorder(),
		httptest.NewRequestWithContext(ctx, http.MethodPost, wp.route("/logout"), strings.NewReader(`{"visitor":"`+s.Visitor+`"}`)))

	assert.Equal(t, 1, wp.ws.Revocations())
	assert.Equal(t, run.StatusCancelled, wp.status(t, open))
}

type whoReply struct {
	Epoch    *int32 `json:"epoch"`
	Identity string `json:"identity"`
}

func (wp *widgetPlane) who(t *testing.T, s sessionReply) whoReply {
	t.Helper()
	got := wp.as(t, s, http.MethodGet, "/session", "")
	require.Equal(t, http.StatusOK, got.status, "%s", got.body)
	assert.Equal(t, "no-store", got.header.Get("Cache-Control"))
	var keys map[string]json.RawMessage
	require.NoError(t, json.Unmarshal(got.body, &keys))
	assert.ElementsMatch(t, []string{"epoch", "identity"}, slices.Collect(maps.Keys(keys)), "no token is issued or extended")
	var out whoReply
	require.NoError(t, json.Unmarshal(got.body, &out))
	require.NotNil(t, out.Epoch)
	require.NotEmpty(t, out.Identity)
	return out
}

func TestWidgetSessionRoute_AnswersAsTheMintDid(t *testing.T) {
	wp := newWidgetPlane(t, nil)
	s := wp.session(t, `{"actor":"actor-canary"}`)
	require.NotNil(t, s.Epoch)
	require.NotEmpty(t, s.Identity)

	who := wp.who(t, s)

	assert.Equal(t, s.Identity, who.Identity)
	assert.Equal(t, *s.Epoch, *who.Epoch)
	for _, raw := range []string{s.Visitor, "actor-canary"} {
		assert.NotContains(t, who.Identity, raw)
	}
}

func TestWidgetSessionRoute_NamesSignedUsersApartFromAnonymousOnes(t *testing.T) {
	wp := newWidgetPlane(t, nil)
	anonymous := wp.session(t, `{}`)
	signed := wp.signed(t, anonymous.Visitor)

	who := wp.who(t, signed)

	assert.NotEqual(t, anonymous.Identity, who.Identity)
	assert.Equal(t, who.Identity, wp.who(t, wp.signed(t, anonymous.Visitor)).Identity)
	assert.NotContains(t, string(wp.as(t, wp.signed(t, "alice@example.com"), http.MethodGet, "/session", "").body), "alice")
}

func TestWidgetSessionRoute_RefusesAsEveryVisitorRouteDoes(t *testing.T) {
	change := func(t *testing.T, wp *widgetPlane, edit func(*widget.Settings)) {
		t.Helper()
		settings := wp.w.Settings
		edit(&settings)
		_, err := wp.widgets.Update(tenant.WithOrg(context.Background(), wp.org), wp.w.ID, settings)
		require.NoError(t, err)
	}
	cases := map[string]func(t *testing.T, wp *widgetPlane) (string, sessionReply){
		"no token": func(_ *testing.T, wp *widgetPlane) (string, sessionReply) {
			return wp.route("/session"), sessionReply{}
		},
		"a forged token": func(t *testing.T, wp *widgetPlane) (string, sessionReply) {
			return wp.route("/session"), sessionReply{Token: wp.session(t, `{}`).Token + "x"}
		},
		"another widget's token": func(t *testing.T, wp *widgetPlane) (string, sessionReply) {
			return "/api/v1/widget/abcdefghijklmnopqrstu/session", wp.session(t, `{}`)
		},
		"sessions ended": func(t *testing.T, wp *widgetPlane) (string, sessionReply) {
			s := wp.session(t, `{}`)
			_, err := wp.widgets.EndSessions(tenant.WithOrg(context.Background(), wp.org), wp.w.ID)
			require.NoError(t, err)
			return wp.route("/session"), s
		},
		"switched off": func(t *testing.T, wp *widgetPlane) (string, sessionReply) {
			s := wp.session(t, `{}`)
			change(t, wp, func(st *widget.Settings) { st.Enabled = false })
			return wp.route("/session"), s
		},
		"signed visitors switched off": func(t *testing.T, wp *widgetPlane) (string, sessionReply) {
			s := wp.signed(t, "alice")
			change(t, wp, func(st *widget.Settings) { st.AllowSigned = false })
			return wp.route("/session"), s
		},
		"revoked by logout": func(t *testing.T, wp *widgetPlane) (string, sessionReply) {
			s := wp.session(t, `{}`)
			require.Equal(t, http.StatusNoContent, wp.logout(t, s.Visitor, s.Token).status)
			return wp.route("/session"), s
		},
	}
	for name, arrange := range cases {
		t.Run(name, func(t *testing.T) {
			wp := newWidgetPlane(t, nil)
			path, s := arrange(t, wp)

			got := wp.do(t, http.MethodGet, path, "", "Authorization", "Bearer "+s.Token)

			require.Equal(t, http.StatusUnauthorized, got.status, "%s", got.body)
			other := wp.do(t, http.MethodGet, strings.TrimSuffix(path, "/session")+"/runs/x", "", "Authorization", "Bearer "+s.Token)
			assert.Equal(t, codeOf(t, other), codeOf(t, got), "it reveals nothing the other routes do not")
			assert.NotContains(t, string(got.body), "identity")
		})
	}
}

func TestWidgetSessionRoute_WritesNothing(t *testing.T) {
	wp := newWidgetPlane(t, nil)
	s := wp.session(t, `{}`)

	wp.who(t, s)
	wp.who(t, wp.signed(t, "alice"))

	threads, _ := wp.written()
	assert.Zero(t, threads)
	assert.Empty(t, wp.runIDs())
	assert.Zero(t, wp.ws.Revocations())
	assert.Empty(t, wp.eu.ids)
}
