package integration_test

import (
	"errors"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"testing"

	"github.com/google/uuid"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"altalune.id/oagent/internal/integration"
	"altalune.id/oagent/internal/kernel/session"
	"altalune.id/oagent/internal/mcpserver"
	"altalune.id/oagent/internal/testutil/fakes"
	"altalune.id/oagent/internal/web/layout"
)

type webFixture struct {
	grants     *fakeGrants
	servers    *fakeServers
	refs       *fakes.PublicIDs
	orgID      uuid.UUID
	userID     uuid.UUID
	projectPub string
	foreignPub string
	mux        *http.ServeMux
}

func newWebFixture(t *testing.T) *webFixture {
	t.Helper()
	refs := fakes.NewPublicIDs()
	f := &webFixture{orgID: uuid.New(), userID: uuid.New(), grants: &fakeGrants{}, servers: &fakeServers{}, refs: refs}
	refs.Org(f.orgID)
	f.projectPub = refs.Project(uuid.New(), f.orgID)
	otherOrg := uuid.New()
	refs.Org(otherOrg)
	f.foreignPub = refs.Project(uuid.New(), otherOrg)
	svc := newService(f.servers, f.grants, yasakuURLs)
	f.mux = http.NewServeMux()
	integration.NewWeb(integration.WebOpts{Kit: layout.Kit{}, Service: svc, Refs: refs}).Register(f.mux)
	return f
}

func (f *webFixture) person() *session.Principal {
	return &session.Principal{UserID: f.userID, Source: session.SourceOIDC, ActiveOrgID: f.orgID, Email: "ada@example.com"}
}

func (f *webFixture) post(p *session.Principal, path string, form url.Values) *httptest.ResponseRecorder {
	req := httptest.NewRequest(http.MethodPost, path, strings.NewReader(form.Encode()))
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	if p != nil {
		req = req.WithContext(session.SIDInto(session.PrincipalInto(req.Context(), *p), "sid-1"))
	}
	rec := httptest.NewRecorder()
	f.mux.ServeHTTP(rec, req)
	return rec
}

func (f *webFixture) form(project string) url.Values {
	return url.Values{"project_id": {project}, "return_to": {"/console/o/acme/projects/web/settings/integrations"}}
}

func TestWeb_StartRedirectsToTheAuthorizeURL(t *testing.T) {
	f := newWebFixture(t)
	rec := f.post(f.person(), "/integrations/yasaku/connect", f.form(f.projectPub))
	assert.Equal(t, http.StatusSeeOther, rec.Code)
	assert.Equal(t, "https://idp.example.com/authorize", rec.Header().Get("Location"))
	assert.Equal(t, "no-referrer", rec.Header().Get("Referrer-Policy"))
	require.Len(t, f.grants.begun, 1)
	got := f.grants.begun[0]
	assert.Equal(t, "sid-1", got.SessionID)
	assert.Equal(t, "ada@example.com", got.LoginHint)
	assert.Equal(t, f.userID, got.UserID)
	assert.Equal(t, f.orgID, got.OrgID)
	assert.Equal(t, "/console/o/acme/projects/web/settings/integrations", got.ReturnPath)
}

func TestWeb_StartRefusesForeignProject(t *testing.T) {
	f := newWebFixture(t)
	for _, project := range []string{f.foreignPub, "unknown"} {
		rec := f.post(f.person(), "/integrations/yasaku/connect", f.form(project))
		assert.Equal(t, http.StatusSeeOther, rec.Code)
		assert.Equal(t, "/console/o/acme/projects/web/settings/integrations?connect=forbidden", rec.Header().Get("Location"))
	}
	assert.Empty(t, f.grants.begun)
}

func TestWeb_StartRefusesSupportSession(t *testing.T) {
	f := newWebFixture(t)
	p := f.person()
	p.Support = &session.Support{}
	rec := f.post(p, "/integrations/yasaku/connect", f.form(f.projectPub))
	assert.Equal(t, http.StatusSeeOther, rec.Code)
	assert.Equal(t, "/login", rec.Header().Get("Location"))
	assert.Empty(t, f.grants.begun)

	rec = f.post(nil, "/integrations/yasaku/connect", f.form(f.projectPub))
	assert.Equal(t, "/login", rec.Header().Get("Location"))
	key := f.person()
	key.Source = session.SourceAPIKey
	rec = f.post(key, "/integrations/yasaku/connect", f.form(f.projectPub))
	assert.Equal(t, "/login", rec.Header().Get("Location"))
}

func TestWeb_StartRefusesReturnOutsideConsole(t *testing.T) {
	f := newWebFixture(t)
	for _, returnTo := range []string{"", "https://evil.example.com/console/", "//evil.example.com/console/", "/login", "/other"} {
		form := f.form(f.projectPub)
		form.Set("return_to", returnTo)
		rec := f.post(f.person(), "/integrations/yasaku/connect", form)
		assert.Equal(t, http.StatusBadRequest, rec.Code, "return_to %q", returnTo)
	}
	assert.Empty(t, f.grants.begun)
}

func TestWeb_StartUnknownListingIs404(t *testing.T) {
	f := newWebFixture(t)
	rec := f.post(f.person(), "/integrations/nope/connect", f.form(f.projectPub))
	assert.Equal(t, http.StatusNotFound, rec.Code)
}

func TestWeb_StartRefusesWholeProjectOnlyCallers(t *testing.T) {
	f := newWebFixture(t)
	p := f.person()
	p.ResourceIDs = []uuid.UUID{uuid.New()}
	rec := f.post(p, "/integrations/yasaku/connect", f.form(f.projectPub))
	assert.Equal(t, "/console/o/acme/projects/web/settings/integrations?connect=forbidden", rec.Header().Get("Location"))
	assert.Empty(t, f.grants.begun)
}

func TestWeb_StartMapsRefusalsToTheConnectReason(t *testing.T) {
	f := newWebFixture(t)
	f.servers.servers = []*mcpserver.Server{{ID: uuid.New(), Name: "yasaku", AuthKind: mcpserver.AuthBearer}}
	rec := f.post(f.person(), "/integrations/yasaku/connect", f.form(f.projectPub))
	assert.Equal(t, http.StatusSeeOther, rec.Code)
	assert.Equal(t, "/console/o/acme/projects/web/settings/integrations?connect=target_conflict", rec.Header().Get("Location"))
	assert.Empty(t, f.grants.begun)
}

func TestWeb_StartKeepsExistingReturnQuery(t *testing.T) {
	f := newWebFixture(t)
	f.servers.servers = []*mcpserver.Server{{ID: uuid.New(), Name: "yasaku", AuthKind: mcpserver.AuthBearer}}
	form := f.form(f.projectPub)
	form.Set("return_to", "/console/o/acme/settings?tab=integrations")
	rec := f.post(f.person(), "/integrations/yasaku/connect", form)
	assert.Equal(t, "/console/o/acme/settings?connect=target_conflict&tab=integrations", rec.Header().Get("Location"))
}

func TestWeb_StartFailuresRenderGeneric500(t *testing.T) {
	boom := errors.New("secret internal detail")

	f := newWebFixture(t)
	f.refs.Err = boom
	rec := f.post(f.person(), "/integrations/yasaku/connect", f.form(f.projectPub))
	assert.Equal(t, http.StatusInternalServerError, rec.Code)
	assert.NotContains(t, rec.Body.String(), "secret internal detail")

	f = newWebFixture(t)
	f.grants.beginErr = boom
	rec = f.post(f.person(), "/integrations/yasaku/connect", f.form(f.projectPub))
	assert.Equal(t, http.StatusInternalServerError, rec.Code)
	assert.NotContains(t, rec.Body.String(), "secret internal detail")
}

func TestWeb_StartRejectsMalformedForm(t *testing.T) {
	f := newWebFixture(t)
	req := httptest.NewRequest(http.MethodPost, "/integrations/yasaku/connect", strings.NewReader("a=%zz"))
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	req = req.WithContext(session.SIDInto(session.PrincipalInto(req.Context(), *f.person()), "sid-1"))
	rec := httptest.NewRecorder()
	f.mux.ServeHTTP(rec, req)
	assert.Equal(t, http.StatusBadRequest, rec.Code)
	assert.Empty(t, f.grants.begun)
}
