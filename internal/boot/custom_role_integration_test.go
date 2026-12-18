//go:build integration

package boot

import (
	"encoding/json"
	"net/http"
	"testing"

	"github.com/google/uuid"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"altalune.id/oagent/apperror"
	"altalune.id/oagent/internal/kernel/tenant"
	"altalune.id/oagent/internal/org"
	"altalune.id/oagent/internal/org/member"
	"altalune.id/oagent/internal/org/role"
	"altalune.id/oagent/scope"
)

// SECURITY: a token reads the custom role held in the org it acts in, never the default org's built-in grant.
func TestMCP_TokenCustomRoleWithoutProviderReadInB(t *testing.T) {
	f := newMCPOAuthFixture(t)
	ctx := t.Context()
	a, b := saveReachOrg(t, f.apiFixture, "org-a", "Org A"), saveReachOrg(t, f.apiFixture, "org-b", "Org B")
	sa, sb := seedTenantRows(t, f.apiFixture, a, "a"), seedTenantRows(t, f.apiFixture, b, "b")
	ada := f.linkedPerson(t, "sub-ada", map[*org.Org]member.Role{a: member.RoleAdmin})
	editor, err := f.svcs.Roles.Create(ctx, member.Requester{Operator: true}, b.ID, role.Input{
		Name: "Agent editor", Permissions: []string{scope.OrgRead, scope.ProjectRead, scope.AgentRead, scope.AgentWrite},
	})
	require.NoError(t, err)
	_, err = f.svcs.Members.AddFromInvite(ctx, b.ID, ada.ID, member.RoleCustom, editor.ID)
	require.NoError(t, err)
	tok := f.token("sub-ada", mcpOAuthAudience, tokenScopes()...)

	bindSearch := func(agentID string) string {
		raw, err := json.Marshal(map[string]any{
			"jsonrpc": "2.0", "id": 1, "method": "tools/call", "params": map[string]any{
				"name": "agent_update_draft",
				"arguments": map[string]any{"id": agentID, "config": map[string]any{
					"instructions": "Be brief.", "web": map[string]any{"search": true},
				}},
			},
		})
		require.NoError(t, err)
		status, _, body := f.mcpCall(t, tok, string(raw))
		require.Equal(t, http.StatusOK, status, string(body))
		return string(body)
	}

	before := sb.snapshot(t, f.apiFixture)
	refused := bindSearch(sb.pub.agent)
	assert.Contains(t, refused, `"isError":true`)
	assert.Contains(t, refused, string(apperror.CodeAgentInvalidGrant), "org B's custom role lacks provider:read")
	assert.Equal(t, before, sb.snapshot(t, f.apiFixture))

	assert.NotContains(t, bindSearch(sa.pub.agent), `"isError":true`, "the admin grant of org A allows it there")
	id, err := uuid.Parse(sb.uuids.agent)
	require.NoError(t, err)
	ag, err := f.svcs.Agents.Get(tenant.WithOrg(ctx, sb.orgB), id)
	require.NoError(t, err)
	assert.False(t, ag.Draft.Web.Search, "org B's agent is unchanged")
}
