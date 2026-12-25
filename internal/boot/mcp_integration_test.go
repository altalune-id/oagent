//go:build integration

package boot

import (
	"encoding/json"
	"io"
	"maps"
	"net/http"
	"slices"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"altalune.id/oagent/internal/apikey"
)

func (f *apiFixture) mcpCall(t *testing.T, bearer, body string) (int, http.Header, []byte) {
	t.Helper()
	req, err := http.NewRequestWithContext(t.Context(), http.MethodPost, f.mcpURL, strings.NewReader(body))
	require.NoError(t, err)
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Accept", "application/json, text/event-stream")
	if bearer != "" {
		req.Header.Set("Authorization", "Bearer "+bearer)
	}
	resp, err := http.DefaultClient.Do(req)
	require.NoError(t, err)
	defer func() { _ = resp.Body.Close() }()
	out, err := io.ReadAll(resp.Body)
	require.NoError(t, err)
	return resp.StatusCode, resp.Header, out
}

func TestMCP_KeyScopesTheToolList(t *testing.T) {
	f := newAPIFixture(t)
	key := f.mint(t, apikey.KindOrg, "agent:read")

	status, _, body := f.mcpCall(t, key, `{"jsonrpc":"2.0","id":1,"method":"tools/list"}`)
	require.Equal(t, http.StatusOK, status, string(body))
	var list struct {
		Result struct {
			Tools []struct{ Name string } `json:"tools"`
		} `json:"result"`
	}
	require.NoError(t, json.Unmarshal(body, &list))
	var names []string
	for _, tool := range list.Result.Tools {
		names = append(names, tool.Name)
	}
	assert.ElementsMatch(t, []string{"agent_get", "agent_list", "agent_version_list", "auth_whoami"}, names)
}

// SECURITY: a key with every provider and MCP server permission still sees no tool that takes a secret.
func TestMCP_KeyScopesTheToolListForProvidersAndServers(t *testing.T) {
	f := newAPIFixture(t)
	key := f.mint(t, apikey.KindOrg, "provider:read", "provider:write", "mcpserver:read", "mcpserver:write")

	status, _, body := f.mcpCall(t, key, `{"jsonrpc":"2.0","id":1,"method":"tools/list"}`)
	require.Equal(t, http.StatusOK, status, string(body))
	var list struct {
		Result struct {
			Tools []struct{ Name string } `json:"tools"`
		} `json:"result"`
	}
	require.NoError(t, json.Unmarshal(body, &list))
	var names []string
	for _, tool := range list.Result.Tools {
		names = append(names, tool.Name)
	}
	assert.ElementsMatch(t, []string{
		"model_provider_get", "model_provider_list", "model_provider_delete",
		"mcp_server_get", "mcp_server_list", "mcp_server_delete", "mcp_server_tools", "auth_whoami",
	}, names)
	for _, never := range []string{"model_provider_create", "model_provider_update", "mcp_server_create", "mcp_server_update"} {
		assert.NotContains(t, names, never)
	}
}

func TestMCP_WhoamiWithAKey(t *testing.T) {
	f := newAPIFixture(t)
	key := f.mint(t, apikey.KindOrg, "agent:read")

	status, _, body := f.mcpCall(t, key, `{"jsonrpc":"2.0","id":1,"method":"tools/call","params":{"name":"auth_whoami","arguments":{}}}`)
	require.Equal(t, http.StatusOK, status, string(body))
	var call struct {
		Result struct {
			IsError           bool           `json:"isError"`
			StructuredContent map[string]any `json:"structuredContent"`
			Content           []struct {
				Text string `json:"text"`
			} `json:"content"`
		} `json:"result"`
	}
	require.NoError(t, json.Unmarshal(body, &call))
	require.False(t, call.Result.IsError, string(body))
	assert.Contains(t, string(body), `\"source\":\"apikey\"`)
}

func TestMCP_BadKeyIs401(t *testing.T) {
	f := newAPIFixture(t)
	status, header, body := f.mcpCall(t, "oagent_nope", `{"jsonrpc":"2.0","id":1,"method":"tools/list"}`)
	assert.Equal(t, http.StatusUnauthorized, status)
	assert.Equal(t, "Bearer", header.Get("WWW-Authenticate"))
	assert.Contains(t, string(body), `"code":"GEN002"`)
}

// No MCP tool answers with a UUID, for a key that sees org B.
func TestMCP_ToolResultsHoldNoUUID(t *testing.T) {
	f := newAPIFixture(t)
	s := seedReach(t, f)
	key := f.mintKey(t, apikey.CreateRequest{OrgID: s.orgB, Kind: apikey.KindOrg, Scopes: mintableScopes(), AllProjects: true})
	status, _, body := f.mcpCall(t, key, `{"jsonrpc":"2.0","id":1,"method":"tools/list"}`)
	require.Equal(t, http.StatusOK, status, string(body))
	var list struct {
		Result struct {
			Tools []struct {
				Name        string `json:"name"`
				InputSchema struct {
					Properties map[string]any `json:"properties"`
				} `json:"inputSchema"`
			} `json:"tools"`
		} `json:"result"`
	}
	require.NoError(t, json.Unmarshal(body, &list))
	require.NotEmpty(t, list.Result.Tools)
	// NOTE: deletes run last, so the other tools still find their rows.
	deletes := func(name string) int {
		if strings.HasSuffix(name, "_delete") || strings.HasSuffix(name, "_clear") {
			return 1
		}
		return 0
	}
	order := list.Result.Tools
	slices.SortStableFunc(order, func(a, b struct {
		Name        string `json:"name"`
		InputSchema struct {
			Properties map[string]any `json:"properties"`
		} `json:"inputSchema"`
	}) int {
		return deletes(a.Name) - deletes(b.Name)
	})
	answered := 0
	for _, tool := range list.Result.Tools {
		args := s.pub.toolArgs(tool.Name, slices.Collect(maps.Keys(tool.InputSchema.Properties)))
		raw, err := json.Marshal(map[string]any{
			"jsonrpc": "2.0", "id": 1, "method": "tools/call", "params": map[string]any{"name": tool.Name, "arguments": args},
		})
		require.NoError(t, err)
		status, _, body := f.mcpCall(t, key, string(raw))
		require.Equal(t, http.StatusOK, status, "%s: %s", tool.Name, body)
		if !strings.Contains(string(body), `"isError":true`) {
			answered++
		}
		assert.Empty(t, uuidShaped.FindAllString(string(body), -1), "%s answered with a UUID: %s", tool.Name, body)
	}
	assert.Greater(t, answered, len(list.Result.Tools)/2, "most tools must succeed for the check to mean anything")
}

func (ids reachIDs) toolArgs(tool string, props []string) map[string]any {
	values := map[string]any{
		"org_id": ids.org, "project_id": ids.project, "invite_id": ids.invite, "user_id": ids.member,
		"delivery_id": ids.delivery, "name": "Probe", "email": "probe@example.com", "role": "member",
		"url": "https://example.com/probe", "event_types": []string{"agent.created"},
		"source_id": ids.source, "seed_url": "https://example.com/docs", "query": "refunds", "end_user_id": ids.endUser,
		"store_id": ids.memoryStore,
	}
	domainIDs := map[string]string{
		"org": ids.org, "project": ids.project, "agent": ids.agent, "webhook": ids.webhook, "channel": ids.connection,
		"mcp_server": ids.server, "model_provider": ids.provider, "knowledge_source": ids.source, "memory": ids.memory, "memory_store": ids.memoryStore,
		"widget": ids.widget,
	}
	args := map[string]any{}
	for _, prop := range props {
		if v, ok := values[snake(prop)]; ok {
			args[prop] = v
		}
		if snake(prop) == "agent_id" && strings.HasPrefix(tool, "widget_") {
			args[prop] = ids.agent
		}
		if prop == "id" {
			args[prop] = toolDomainID(domainIDs, tool)
		}
	}
	return args
}

func toolDomainID(ids map[string]string, tool string) string {
	parts := strings.SplitN(tool, "_", 3)
	if len(parts) > 2 {
		if id, ok := ids[parts[0]+"_"+parts[1]]; ok {
			return id
		}
	}
	return ids[parts[0]]
}

func snake(name string) string {
	var b strings.Builder
	for _, r := range name {
		if r >= 'A' && r <= 'Z' {
			b.WriteByte('_')
			r += 'a' - 'A'
		}
		b.WriteRune(r)
	}
	return b.String()
}

func TestMCP_KeyScopesTheToolListForChannels(t *testing.T) {
	f := newAPIFixture(t)
	key := f.mint(t, apikey.KindOrg, "channel:read", "channel:write")

	status, _, body := f.mcpCall(t, key, `{"jsonrpc":"2.0","id":1,"method":"tools/list"}`)
	require.Equal(t, http.StatusOK, status, string(body))
	var list struct {
		Result struct {
			Tools []struct{ Name string } `json:"tools"`
		} `json:"result"`
	}
	require.NoError(t, json.Unmarshal(body, &list))
	var names []string
	for _, tool := range list.Result.Tools {
		names = append(names, tool.Name)
	}
	assert.ElementsMatch(t, []string{"channel_connection_get", "channel_connection_list", "channel_connection_delete", "auth_whoami"}, names,
		"no create, update or rotate tool: secrets never travel over MCP")
}
