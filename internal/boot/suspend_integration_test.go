//go:build integration

package boot

import (
	"encoding/json"
	"io"
	"net/http"
	"net/url"
	"strings"
	"testing"
	"time"

	"connectrpc.com/connect"
	"github.com/altalune-id/oidcrp/oidcrptest"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"altalune.id/oagent/internal/apikey"
	"altalune.id/oagent/internal/kernel/session"
	"altalune.id/oagent/internal/org"
	"altalune.id/oagent/internal/org/member"
)

func (f *apiFixture) postLoginJSON(t *testing.T, email, password string) (int, string) {
	t.Helper()
	form := url.Values{"email": {email}, "password": {password}}
	req, err := http.NewRequestWithContext(t.Context(), http.MethodPost, strings.TrimSuffix(f.url, "/api")+"/login", strings.NewReader(form.Encode()))
	require.NoError(t, err)
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	req.Header.Set("Accept", "application/json")
	resp, err := http.DefaultClient.Do(req)
	require.NoError(t, err)
	defer func() { _ = resp.Body.Close() }()
	body, err := io.ReadAll(resp.Body)
	require.NoError(t, err)
	return resp.StatusCode, string(body)
}

func TestSuspended_RefusedOnEverySurface(t *testing.T) {
	f := newMCPOAuthFixture(t)
	ctx := t.Context()
	acme := f.newOrg(t, "acme-org")
	ada := f.linkedPerson(t, "sub-ada", map[*org.Org]member.Role{acme: member.RoleAdmin})
	cookie, _ := f.signInCookie(t, ada.Email)
	exp := time.Now().Add(time.Hour)
	personal := f.mintKey(t, apikey.CreateRequest{OrgID: acme.ID, Kind: apikey.KindPersonal, Scopes: []string{"agent:read"}, AllProjects: true, CreatedBy: ada.ID, ExpiresAt: &exp})
	orgKey := f.mintKey(t, apikey.CreateRequest{OrgID: acme.ID, Kind: apikey.KindOrg, Scopes: []string{"agent:read"}, AllProjects: true, CreatedBy: ada.ID, ExpiresAt: &exp})
	tok := f.token("sub-ada", mcpOAuthAudience, "member:read")

	_, err := f.whoami(t, "Cookie", cookie)
	require.NoError(t, err)
	_, err = f.whoami(t, "Authorization", "Bearer "+personal)
	require.NoError(t, err)
	status, _, body := f.mcpCall(t, tok, toolCall("member_list", map[string]any{"orgId": acme.PublicID}))
	require.Equal(t, http.StatusOK, status, string(body))

	require.NoError(t, f.svcs.Users.Suspend(ctx, ada.ID, time.Now()))

	status, raw := f.postLoginJSON(t, ada.Email, "quiet-forest-lamp-9")
	assert.Equal(t, http.StatusForbidden, status, raw)
	var login map[string]string
	require.NoError(t, json.Unmarshal([]byte(raw), &login))
	assert.Equal(t, "AUT008", login["code"], "local sign-in")

	_, err = f.whoami(t, "Cookie", cookie)
	assert.Equal(t, connect.CodePermissionDenied, connect.CodeOf(err), "existing session on /api")
	assert.Equal(t, "AUT008", connectCode(t, err))

	status, hdr, body := f.mcpCall(t, tok, toolCall("member_list", map[string]any{"orgId": acme.PublicID}))
	assert.Equal(t, http.StatusForbidden, status, "token on /mcp: %s", body)
	assert.Contains(t, string(body), "AUT008")
	assert.Empty(t, hdr.Get("WWW-Authenticate"))

	_, err = f.whoami(t, "Authorization", "Bearer "+personal)
	assert.Equal(t, connect.CodePermissionDenied, connect.CodeOf(err), "personal key on /api")
	assert.Equal(t, "AUT008", connectCode(t, err))

	_, err = f.whoami(t, "Authorization", "Bearer "+orgKey)
	assert.NoError(t, err, "an org key acts for the org and keeps working")
}

func TestSuspended_OIDCSignInRefused(t *testing.T) {
	a := newOIDCApp(t, true)
	rec := a.signIn(t, oidcrptest.User{Subject: "sub-root", Email: "root@example.com", EmailVerified: true})
	require.Equal(t, http.StatusSeeOther, rec.Code, rec.Body.String())
	root, err := a.svcs.Users.ByEmail(t.Context(), "root@example.com")
	require.NoError(t, err)
	require.NoError(t, a.svcs.Users.Suspend(t.Context(), root.ID, time.Now()))

	rec = a.signIn(t, oidcrptest.User{Subject: "sub-root", Email: "root@example.com", EmailVerified: true})
	assert.Equal(t, http.StatusForbidden, rec.Code)
	assert.Contains(t, rec.Body.String(), "AUT008")
	assert.Nil(t, cookieNamed(rec, session.CookieName))
}
