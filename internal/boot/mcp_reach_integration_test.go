//go:build integration

package boot

import (
	"cmp"
	"encoding/json"
	"maps"
	"net/http"
	"slices"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"altalune.id/oagent/apperror"
	"altalune.id/oagent/internal/kernel/authz"
	"altalune.id/oagent/internal/org"
	"altalune.id/oagent/internal/org/member"
	rootmcp "altalune.id/oagent/mcp"
	"altalune.id/oagent/scope"
)

var unexercisedTools = map[string]string{
	"knowledge_source_create_url": "the fixture enables no knowledge backend",
	"knowledge_source_refresh":    "the seeded source is an upload, which never refreshes",
	"memory_store_create":         "the probe names a memory backend the fixture does not enable",
	"agent_update_draft":          "the probe sends no config",
	"approval_decide":             "the seeded approval is on an API thread, which its app answers",
	"widget_create":               "the seeded agent already has a widget",
}

var lastTools = map[string]int{"memory_delete": 3, "memory_clear": 4, "memory_store_delete": 5, "end_user_delete": 6, "widget_delete": 7}

type orgTool struct {
	name  string
	props []string
	weak  bool
}

func adminTokenTools(t *testing.T, f *apiFixture, bearer string) []orgTool {
	t.Helper()
	status, _, body := f.mcpCall(t, bearer, `{"jsonrpc":"2.0","id":1,"method":"tools/list"}`)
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
	listed := map[string][]string{}
	for _, tool := range list.Result.Tools {
		listed[tool.Name] = slices.Collect(maps.Keys(tool.InputSchema.Properties))
	}
	reg := mcpRegistry(f.svcs)
	weak, strong := member.BuiltinPermissions(member.RoleMember), member.BuiltinPermissions(member.RoleAdmin)
	grants := func(role []string, perms []string) bool {
		return !slices.ContainsFunc(perms, func(p string) bool { return !scope.Grants(role, p) || !scope.Holds(p, scope.HolderPerson) })
	}
	var tools []orgTool
	specs := map[string]rootmcp.ToolSpec{}
	for _, name := range reg.Names() {
		spec, _ := reg.Spec(name)
		perms := slices.DeleteFunc(slices.Clone(spec.Scopes), func(p string) bool { return p == authz.AnyAuthenticated || p == authz.PersonOnly })
		if spec.AppOnly || len(perms) == 0 || !grants(strong, perms) {
			continue
		}
		props, ok := listed[name]
		require.True(t, ok, "%s is callable in an admin's org but missing from tools/list", name)
		specs[name] = spec
		tools = append(tools, orgTool{name: name, props: props, weak: grants(weak, perms)})
	}
	rank := func(name string) int {
		if r, ok := lastTools[name]; ok {
			return r
		}
		switch spec := specs[name]; {
		case spec.Destructive:
			return 2
		case spec.Mutation:
			return 1
		}
		return 0
	}
	slices.SortFunc(tools, func(a, b orgTool) int {
		return cmp.Or(cmp.Compare(rank(a.name), rank(b.name)), strings.Compare(a.name, b.name))
	})
	return tools
}

func (ids reachIDs) callArgs(tool string, props []string) map[string]any {
	args := ids.toolArgs(tool, props)
	more := map[string]any{"agentId": ids.agent, "runId": ids.run, "threadId": ids.thread}
	for _, prop := range props {
		if v, ok := more[prop]; ok {
			args[prop] = v
		}
	}
	if _, ok := args["id"]; ok && strings.HasPrefix(tool, "approval_") {
		args["id"] = ids.approval
	}
	if _, ok := args["id"]; ok && strings.HasPrefix(tool, "end_user_") {
		args["id"] = ids.endUser
	}
	return args
}

func tokenScopes() []string {
	return slices.DeleteFunc(scope.Names(), func(n string) bool { return !scope.Holds(n, scope.HolderPerson) })
}

// SECURITY: a token in two orgs acts in each with the grant held there, whichever org is the default.
func TestMCP_TokenInTwoOrgsIsCheckedPerOrg(t *testing.T) {
	for name, roles := range map[string]struct{ first, second member.Role }{
		"default org weaker":   {member.RoleMember, member.RoleAdmin},
		"default org stronger": {member.RoleAdmin, member.RoleMember},
	} {
		t.Run(name, func(t *testing.T) {
			f := newMCPOAuthFixture(t)
			a, b := saveReachOrg(t, f.apiFixture, "org-a", "Org A"), saveReachOrg(t, f.apiFixture, "org-b", "Org B")
			sa, sb := seedTenantRows(t, f.apiFixture, a, "a"), seedTenantRows(t, f.apiFixture, b, "b")
			ada := f.linkedPerson(t, "sub-ada", map[*org.Org]member.Role{a: roles.first})
			_, err := f.svcs.Members.Add(t.Context(), b.ID, ada.ID, roles.second)
			require.NoError(t, err)
			tok := f.token("sub-ada", mcpOAuthAudience, tokenScopes()...)
			call := func(tool orgTool, ids reachIDs) (bool, apperror.Kind, string) {
				status, _, body := f.mcpCall(t, tok, toolCall(tool.name, ids.callArgs(tool.name, tool.props)))
				require.Equal(t, http.StatusOK, status, "%s: %s", tool.name, body)
				if !strings.Contains(string(body), `"isError":true`) {
					return true, apperror.KindUnknown, string(body)
				}
				var res struct {
					Result struct {
						Content []struct {
							Text string `json:"text"`
						} `json:"content"`
					} `json:"result"`
				}
				require.NoError(t, json.Unmarshal(body, &res))
				require.NotEmpty(t, res.Result.Content, string(body))
				var payload rootmcp.ErrorPayload
				require.NoError(t, json.Unmarshal([]byte(res.Result.Content[0].Text), &payload))
				return false, apperror.KindOf(apperror.Code(payload.Code)), string(body)
			}
			tools := adminTokenTools(t, f.apiFixture, tok)
			for name := range unexercisedTools {
				require.True(t, slices.ContainsFunc(tools, func(tool orgTool) bool { return tool.name == name }), "unexercisedTools names %s, which is not a tool", name)
			}
			weaker := sa
			if roles.first == member.RoleAdmin {
				weaker = sb
			}

			before := weaker.snapshot(t, f.apiFixture)
			refused := 0
			for _, tool := range tools {
				if tool.weak {
					continue
				}
				ok, kind, body := call(tool, weaker.pub)
				assert.False(t, ok, "%s acted in the org where the person is a member: %s", tool.name, body)
				assert.Contains(t, []apperror.Kind{apperror.KindNotFound, apperror.KindForbidden}, kind, "%s must be refused by reach: %s", tool.name, body)
				refused++
			}
			require.NotZero(t, refused)
			assert.Equal(t, before, weaker.snapshot(t, f.apiFixture), "the member's org is unchanged")

			for _, tool := range tools {
				if tool.weak == (roles.first == member.RoleMember) {
					continue
				}
				ok, kind, body := call(tool, sb.pub)
				reason, unexercised := unexercisedTools[tool.name]
				if !unexercised {
					assert.True(t, ok, "%s failed in the org that grants it: %s", tool.name, body)
					continue
				}
				assert.NotContains(t, []apperror.Kind{apperror.KindNotFound, apperror.KindForbidden}, kind,
					"%s (%s) must fail for that reason, not reach: %s", tool.name, reason, body)
			}
		})
	}
}
