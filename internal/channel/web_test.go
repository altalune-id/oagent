package channel_test

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"altalune.id/oagent/apperror"
	"altalune.id/oagent/internal/channel"
	"altalune.id/oagent/internal/kernel/session"
	"altalune.id/oagent/internal/oauthgrant"
	"altalune.id/oagent/internal/testutil/fakes"
	"altalune.id/oagent/internal/web/layout"
	"altalune.id/oagent/scope"
)

type fakeConnector struct {
	begun    []oauthgrant.BeginInput
	beginErr error
}

func (c *fakeConnector) Begin(_ context.Context, in oauthgrant.BeginInput) (string, error) {
	c.begun = append(c.begun, in)
	return "https://idp.example.com/authorize", c.beginErr
}

type webWorld struct {
	conn      *fakeConnector
	store     *fakes.ChannelStore
	token     *channel.Connection
	orgID     uuid.UUID
	userID    uuid.UUID
	mux       *http.ServeMux
	returnURL string
}

func newWebWorld(t *testing.T) *webWorld {
	t.Helper()
	refs := fakes.NewPublicIDs()
	w := &webWorld{conn: &fakeConnector{}, store: &fakes.ChannelStore{}, orgID: uuid.New(), userID: uuid.New(), returnURL: "/console/o/acme/projects/web/agents/a/channels/whatsapp"}
	refs.Org(w.orgID)
	project, agent := uuid.New(), uuid.New()
	refs.Project(project, w.orgID)
	refs.Resource(agent, w.orgID)
	svc := channel.NewService(w.store, fakes.Transactor{}, refs, apperror.NewReporter(nil, false).Unexpected)
	tok, err := channel.NewToken(w.orgID, project, agent, channel.Input{BaseURL: "https://wa.example/"}, time.Now())
	require.NoError(t, err)
	w.token = tok
	w.store.Connections = map[uuid.UUID]*channel.Connection{tok.ID: tok}
	w.mux = http.NewServeMux()
	channel.NewWeb(channel.WebOpts{Kit: layout.Kit{}, Service: svc, Connector: w.conn}).Register(w.mux)
	return w
}

func (w *webWorld) person() *session.Principal {
	return &session.Principal{UserID: w.userID, Source: session.SourceOIDC, ActiveOrgID: w.orgID, Email: "ada@example.com"}
}

func (w *webWorld) post(p *session.Principal, publicID string, returnTo string) *httptest.ResponseRecorder {
	form := url.Values{"return_to": {returnTo}}
	req := httptest.NewRequest(http.MethodPost, "/channels/"+publicID+"/connect", strings.NewReader(form.Encode()))
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	if p != nil {
		req = req.WithContext(session.SIDInto(session.PrincipalInto(req.Context(), *p), "sid-1"))
	}
	rec := httptest.NewRecorder()
	w.mux.ServeHTTP(rec, req)
	return rec
}

func TestWeb_StartRedirectsToIssuer(t *testing.T) {
	w := newWebWorld(t)
	rec := w.post(w.person(), w.token.PublicID, w.returnURL)

	assert.Equal(t, http.StatusSeeOther, rec.Code)
	assert.Equal(t, "https://idp.example.com/authorize", rec.Header().Get("Location"))
	assert.Equal(t, "no-referrer", rec.Header().Get("Referrer-Policy"))
	require.Len(t, w.conn.begun, 1)
	got := w.conn.begun[0]
	assert.Equal(t, "https://wa.example/api", got.Resource)
	assert.Equal(t, channel.ConnectScopes, got.Scopes)
	assert.Equal(t, scope.ChannelWrite, got.Permission)
	assert.Equal(t, oauthgrant.PendingTarget{Kind: oauthgrant.TargetChannelConnection, Ref: w.token.PublicID}, got.Target)
	assert.Equal(t, "sid-1", got.SessionID)
	assert.Equal(t, "ada@example.com", got.LoginHint)
	assert.Equal(t, w.userID, got.UserID)
	assert.Equal(t, w.token.ProjectID, got.ProjectID)
	assert.Equal(t, w.returnURL, got.ReturnPath)
}

func TestWeb_StartRefusesForeignProject(t *testing.T) {
	w := newWebWorld(t)
	other := w.person()
	other.ActiveOrgID = uuid.New()
	restricted := w.person()
	restricted.ResourceIDs = []uuid.UUID{uuid.New()}

	for name, rec := range map[string]*httptest.ResponseRecorder{
		"another org":  w.post(other, w.token.PublicID, w.returnURL),
		"unknown":      w.post(w.person(), "nope", w.returnURL),
		"one resource": w.post(restricted, w.token.PublicID, w.returnURL),
	} {
		assert.Equal(t, http.StatusSeeOther, rec.Code, name)
		assert.Equal(t, w.returnURL+"?connect=forbidden", rec.Header().Get("Location"), name)
	}
	assert.Empty(t, w.conn.begun)
}

func TestWeb_StartRefusesSessionsAndReturns(t *testing.T) {
	w := newWebWorld(t)
	support := w.person()
	support.Support = &session.Support{}
	key := w.person()
	key.Source = session.SourceAPIKey
	for name, p := range map[string]*session.Principal{"support": support, "key": key, "none": nil} {
		rec := w.post(p, w.token.PublicID, w.returnURL)
		assert.Equal(t, "/login", rec.Header().Get("Location"), name)
	}
	for _, returnTo := range []string{"", "https://evil.example.com/console/", "//evil.example.com/console/", "/login"} {
		assert.Equal(t, http.StatusBadRequest, w.post(w.person(), w.token.PublicID, returnTo).Code, returnTo)
	}
	assert.Empty(t, w.conn.begun)
}

func TestWeb_StartMapsRefusalsAndFailures(t *testing.T) {
	w := newWebWorld(t)
	w.conn.beginErr = &oauthgrant.ConnectRefusedError{Reason: oauthgrant.RefusedISSUnsupported}
	rec := w.post(w.person(), w.token.PublicID, w.returnURL)
	assert.Equal(t, w.returnURL+"?connect=iss_unsupported", rec.Header().Get("Location"))

	w.conn.beginErr = errors.New("secret internal detail")
	rec = w.post(w.person(), w.token.PublicID, w.returnURL)
	assert.Equal(t, http.StatusInternalServerError, rec.Code)
	assert.NotContains(t, rec.Body.String(), "secret internal detail")
}
