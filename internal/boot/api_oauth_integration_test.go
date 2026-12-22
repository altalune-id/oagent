//go:build integration

package boot

import (
	"encoding/json"
	"errors"
	"net/http"
	"strings"
	"testing"
	"time"

	"connectrpc.com/connect"
	"github.com/altalune-id/oidcrp/oidcrptest"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"google.golang.org/protobuf/types/known/timestamppb"

	"altalune.id/oagent/apperror"
	"altalune.id/oagent/config"
	apikeyv1 "altalune.id/oagent/gen/go/apikey/v1"
	"altalune.id/oagent/gen/go/apikey/v1/apikeyv1connect"
	apperrorv1 "altalune.id/oagent/gen/go/apperror/v1"
	authv1 "altalune.id/oagent/gen/go/auth/v1"
	"altalune.id/oagent/gen/go/auth/v1/authv1connect"
	"altalune.id/oagent/internal/org"
	"altalune.id/oagent/internal/org/member"
)

const apiOAuthAudience = "https://oagent.example.com/api"

func newAPIOAuthFixture(t *testing.T, configure ...func(*config.Config)) *mcpOAuthFixture {
	t.Helper()
	idp := oidcrptest.New(t)
	return &mcpOAuthFixture{apiFixture: startAPIFixture(t, idp, configure...), idp: idp}
}

func TestAPIOAuth_APITokenIsAccepted(t *testing.T) {
	f := newAPIOAuthFixture(t)
	acme := f.newOrg(t, "acme-org")
	f.linkedPerson(t, "sub-ada", map[*org.Org]member.Role{acme: member.RoleOwner})

	client := authv1connect.NewAuthServiceClient(http.DefaultClient, f.url)
	resp, err := client.Whoami(t.Context(), withBearer(connect.NewRequest(&authv1.WhoamiRequest{}), f.token("sub-ada", apiOAuthAudience, "agent:read")))
	require.NoError(t, err)
	assert.Equal(t, "token", resp.Msg.GetSource())
}

// SECURITY: an /api token is not a /mcp token.
func TestAPIOAuth_APITokenIsRefusedOnMCP(t *testing.T) {
	f := newAPIOAuthFixture(t)
	acme := f.newOrg(t, "acme-org")
	f.linkedPerson(t, "sub-ada", map[*org.Org]member.Role{acme: member.RoleOwner})

	status, _, body := f.mcpCall(t, f.token("sub-ada", apiOAuthAudience, "agent:read"), toolCall("auth_whoami", map[string]any{}))
	assert.Equal(t, http.StatusUnauthorized, status, string(body))
}

func TestAPIOAuth_TokenWorksWithoutMCP(t *testing.T) {
	f := newAPIOAuthFixture(t, func(c *config.Config) { c.MCP.Enabled = false })
	require.NotNil(t, f.svcs.APITokens)
	require.Nil(t, f.svcs.MCPTokens)
	acme := f.newOrg(t, "acme-org")
	f.linkedPerson(t, "sub-ada", map[*org.Org]member.Role{acme: member.RoleOwner})

	client := authv1connect.NewAuthServiceClient(http.DefaultClient, f.url)
	resp, err := client.Whoami(t.Context(), withBearer(connect.NewRequest(&authv1.WhoamiRequest{}), f.token("sub-ada", apiOAuthAudience, "agent:read")))
	require.NoError(t, err)
	assert.Equal(t, "token", resp.Msg.GetSource())
}

func TestAPIOAuth_TokenCannotMintAKey(t *testing.T) {
	f := newAPIOAuthFixture(t)
	acme := f.newOrg(t, "acme-org")
	f.linkedPerson(t, "sub-ada", map[*org.Org]member.Role{acme: member.RoleOwner})
	keys := func() int {
		var n int
		require.NoError(t, f.db.QueryRowContext(t.Context(), `SELECT count(*) FROM api_keys`).Scan(&n))
		return n
	}
	before := keys()

	_, err := apikeyv1connect.NewAPIKeyServiceClient(http.DefaultClient, f.url).CreateAPIKey(t.Context(), withBearer(connect.NewRequest(&apikeyv1.CreateAPIKeyRequest{
		OrgId: acme.PublicID, Kind: "personal", Name: "k", Scopes: []string{"agent:read"}, AllProjects: true,
		ExpiresAt: timestamppb.New(time.Now().Add(time.Hour)),
	}), f.token("sub-ada", apiOAuthAudience, "agent:read", "apikey:write")))
	require.Error(t, err)
	code, meta := apiErrorDetail(err)
	assert.Equal(t, apperror.Code("GEN007"), code)
	assert.Equal(t, "@notoken", meta["permission"])
	assert.Equal(t, before, keys(), "no key row was written")
}

func apiErrorDetail(err error) (apperror.Code, map[string]string) {
	cerr, ok := errors.AsType[*connect.Error](err)
	if !ok {
		return "", nil
	}
	for _, d := range cerr.Details() {
		v, derr := d.Value()
		if derr != nil {
			continue
		}
		if det, ok := v.(*apperrorv1.ErrorDetail); ok {
			return apperror.Code(det.GetCode()), det.GetMeta()
		}
	}
	return "", nil
}

func TestAPIOAuth_ServesProtectedResourceMetadata(t *testing.T) {
	fetch := func(f *mcpOAuthFixture) map[string]any {
		resp, err := http.Get(strings.TrimSuffix(f.url, "/api") + "/.well-known/oauth-protected-resource/api")
		require.NoError(t, err)
		defer func() { _ = resp.Body.Close() }()
		require.Equal(t, http.StatusOK, resp.StatusCode)
		var doc map[string]any
		require.NoError(t, json.NewDecoder(resp.Body).Decode(&doc))
		return doc
	}

	f := newAPIOAuthFixture(t, func(c *config.Config) { c.OIDC.CLIClientID = "oagent-cli" })
	doc := fetch(f)
	assert.Equal(t, apiOAuthAudience, doc["resource"])
	assert.Equal(t, []any{f.idp.Issuer()}, doc["authorization_servers"])
	assert.Equal(t, "oagent-cli", doc["cli_client_id"])
	scopes, _ := doc["scopes_supported"].([]any)
	assert.Contains(t, scopes, "agent:read")
	assert.NotContains(t, scopes, "apikey:write", "no token may hold it")
	for _, s := range scopes {
		assert.False(t, strings.HasPrefix(s.(string), "@"), s)
	}

	assert.NotContains(t, fetch(newAPIOAuthFixture(t)), "cli_client_id")
}
