package controlplane

import (
	"maps"
	"slices"
	"strconv"
	"strings"
	"testing"
	"time"

	"buf.build/gen/go/bufbuild/protovalidate/protocolbuffers/go/buf/validate"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"google.golang.org/protobuf/proto"
	"google.golang.org/protobuf/reflect/protoreflect"
	"google.golang.org/protobuf/reflect/protoregistry"
	"google.golang.org/protobuf/types/known/timestamppb"

	"altalune.id/oagent/apperror"
	agentv1 "altalune.id/oagent/gen/go/agent/v1"
	apikeyv1 "altalune.id/oagent/gen/go/apikey/v1"
	approvalv1 "altalune.id/oagent/gen/go/approval/v1"
	authv1 "altalune.id/oagent/gen/go/auth/v1"
	channelv1 "altalune.id/oagent/gen/go/channel/v1"
	invitev1 "altalune.id/oagent/gen/go/invite/v1"
	mcpserverv1 "altalune.id/oagent/gen/go/mcpserver/v1"
	memberv1 "altalune.id/oagent/gen/go/member/v1"
	modelproviderv1 "altalune.id/oagent/gen/go/modelprovider/v1"
	orgv1 "altalune.id/oagent/gen/go/org/v1"
	projectv1 "altalune.id/oagent/gen/go/project/v1"
	threadv1 "altalune.id/oagent/gen/go/thread/v1"
	webhookv1 "altalune.id/oagent/gen/go/webhook/v1"
	webtoolv1 "altalune.id/oagent/gen/go/webtool/v1"
	"altalune.id/oagent/internal/permission"
	"altalune.id/oagent/nanoid"
)

//nolint:gochecknoglobals // a fixed allowlist.
var unruled = map[string]string{
	"widget.v1.UpdateWidgetRequest.expected_updated_at":   "optional; any time is valid, and one that does not match refuses the write",
	"auth.v1.WhoamiRequest":                               "empty request",
	"auth.v1.SignOutEverywhereRequest":                    "empty request",
	"auth.v1.ListMyInvitesRequest":                        "empty request",
	"org.v1.ListOrgsRequest":                              "empty request",
	"admin.v1.ExitSupportRequest":                         "empty request",
	"admin.v1.ListOrgsRequest":                            "empty request",
	"admin.v1.ListUsersRequest":                           "empty request",
	"channel.v1.GetChannelSettingsRequest":                "empty request",
	"channel.v1.UpdateConnectionRequest.enabled":          "an optional bool; unset keeps the switch",
	"channel.v1.SetConnectionSecretRequest.drop_previous": "a bool; true retires the previous secret",
	"approval.v1.DecideApprovalRequest.approved":          "a bool; false rejects",

	"apikey.v1.CreateAPIKeyRequest.all_projects":            "a bool; the domain checks it against project_ids (KEY005)",
	"webhook.v1.UpdateWebhookRequest.active":                "a bool; false deactivates",
	"mcpserver.v1.CreateMcpServerRequest.trusted":           "a bool; true lets read-only hints skip approval",
	"mcpserver.v1.UpdateMcpServerRequest.trusted":           "a bool; true lets read-only hints skip approval",
	"memory.v1.CreateMemoryStoreRequest.remember_api_users": "a bool; true lets agents remember named API users",
	"widget.v1.CreateWidgetRequest.enabled":                 "a bool; true needs a signing secret (WGT006)",
	"widget.v1.CreateWidgetRequest.allow_anonymous":         "a bool; true needs a daily cap and a cost limit (WGT007)",
	"widget.v1.CreateWidgetRequest.allow_signed":            "a bool",
	"widget.v1.CreateWidgetRequest.direct_link":             "a bool",
	"widget.v1.CreateWidgetRequest.config":                  "an optional message; its fields carry rules",
	"widget.v1.UpdateWidgetRequest.enabled":                 "a bool; true needs a signing secret (WGT006)",
	"widget.v1.UpdateWidgetRequest.allow_anonymous":         "a bool; true needs a daily cap and a cost limit (WGT007)",
	"widget.v1.UpdateWidgetRequest.allow_signed":            "a bool",
	"widget.v1.UpdateWidgetRequest.direct_link":             "a bool",
	"widget.v1.UpdateWidgetRequest.config":                  "an optional message; its fields carry rules",
	"webhook.v1.ListWebhookDeliveriesRequest.limit":         "any int32 works today: clamped to 1..50",
}

// SECURITY: every RPC request is checked before its handler; a field with no rule must be allowlisted with a reason.
func TestEveryRequestFieldHasARule(t *testing.T) {
	var missing []string
	for procedure := range permission.Table() {
		service, method, ok := strings.Cut(strings.TrimPrefix(procedure, "/"), "/")
		require.True(t, ok, procedure)
		desc, err := protoregistry.GlobalFiles.FindDescriptorByName(protoreflect.FullName(service + "." + method))
		require.NoError(t, err, procedure)
		md, ok := desc.(protoreflect.MethodDescriptor)
		require.True(t, ok, procedure)

		input := md.Input()
		name := string(input.FullName())
		if _, ok := unruled[name]; ok {
			assert.Zero(t, input.Fields().Len(), "%s is allowlisted as empty but has fields", name)
			continue
		}
		for i := range input.Fields().Len() {
			field := input.Fields().Get(i)
			key := name + "." + string(field.Name())
			if _, ok := unruled[key]; ok {
				continue
			}
			if !hasRule(field) {
				missing = append(missing, key)
			}
		}
	}
	slices.Sort(missing)
	assert.Empty(t, missing, "request fields with no buf.validate rule; add one or allowlist it with a reason")
}

func TestUnruledListsOnlyRealFields(t *testing.T) {
	for key := range unruled {
		if desc, err := protoregistry.GlobalFiles.FindDescriptorByName(protoreflect.FullName(key)); err == nil {
			_, isMsg := desc.(protoreflect.MessageDescriptor)
			_, isField := desc.(protoreflect.FieldDescriptor)
			assert.True(t, isMsg || isField, key)
			continue
		}
		t.Errorf("%s is allowlisted but does not exist", key)
	}
}

func customRuleIDs(t *testing.T) []string {
	t.Helper()
	seen := map[string]bool{}
	for procedure := range permission.Table() {
		service, method, _ := strings.Cut(strings.TrimPrefix(procedure, "/"), "/")
		desc, err := protoregistry.GlobalFiles.FindDescriptorByName(protoreflect.FullName(service + "." + method))
		require.NoError(t, err, procedure)
		md, ok := desc.(protoreflect.MethodDescriptor)
		require.True(t, ok, procedure)
		for i := range md.Input().Fields().Len() {
			rules := fieldRules(md.Input().Fields().Get(i))
			for _, r := range [...]*validate.FieldRules{rules, rules.GetRepeated().GetItems()} {
				for _, cel := range r.GetCel() {
					seen[cel.GetId()] = true
				}
				for _, cel := range predefinedRules(r.GetString()) {
					seen[cel.GetId()] = true
				}
			}
		}
	}
	return slices.Sorted(maps.Keys(seen))
}

func predefinedRules(r *validate.StringRules) []*validate.Rule {
	var out []*validate.Rule
	if r == nil {
		return nil
	}
	r.ProtoReflect().Range(func(fd protoreflect.FieldDescriptor, v protoreflect.Value) bool {
		if !fd.IsExtension() || fd.Kind() != protoreflect.BoolKind || !v.Bool() {
			return true
		}
		if p, ok := proto.GetExtension(fd.Options(), validate.E_Predefined).(*validate.PredefinedRules); ok {
			out = append(out, p.GetCel()...)
		}
		return true
	})
	return out
}

func fieldRules(field protoreflect.FieldDescriptor) *validate.FieldRules {
	opts := field.Options()
	if opts == nil || !proto.HasExtension(opts, validate.E_Field) {
		return nil
	}
	rules, _ := proto.GetExtension(opts, validate.E_Field).(*validate.FieldRules)
	return rules
}

func hasRule(field protoreflect.FieldDescriptor) bool {
	opts := field.Options()
	if opts == nil || !proto.HasExtension(opts, validate.E_Field) {
		return false
	}
	rules, ok := proto.GetExtension(opts, validate.E_Field).(*validate.FieldRules)
	if !ok || rules == nil {
		return false
	}
	return rules.GetRequired() || len(rules.GetCel()) > 0 || rules.GetType() != nil
}

const goodID = "abcdefghjkmnpqrstuvwx"

type ruleCase struct {
	name   string
	msg    proto.Message
	field  string
	reason apperror.FieldReason
}

func TestRequestRules_Accept(t *testing.T) {
	v := newTestValidator(t)
	future := timestamppb.New(time.Now().Add(time.Hour))
	accepted := []struct {
		name string
		msg  proto.Message
	}{
		{"public id", &orgv1.GetOrgRequest{Id: goodID}},
		{"approvals with no status", &approvalv1.ListApprovalsRequest{ProjectId: goodID}},
		{"approvals by status and agent", &approvalv1.ListApprovalsRequest{ProjectId: goodID, AgentId: goodID, Status: "expired"}},
		{"decided approvals", &approvalv1.ListApprovalsRequest{ProjectId: goodID, Status: "decided"}},
		{"a reject with a 4000-character reason", &approvalv1.DecideApprovalRequest{Id: goodID, Text: strings.Repeat("é", 4000)}},
		{"free_when at its limits", freeWhen(func(c []*agentv1.FreeCondition) []*agentv1.FreeCondition {
			c[0].Arg, c[0].Values = "_"+strings.Repeat("a", 63), append(slices.Repeat([]string{"1"}, 15), `"`+strings.Repeat("x", 254)+`"`)
			for range 7 {
				c = append(c, &agentv1.FreeCondition{Arg: "dry_run", Values: []string{"true", `{"a":1}`}})
			}
			return c
		})},
		{"padded name the domain trims", &orgv1.UpdateOrgRequest{Id: goodID, Name: "  " + strings.Repeat("é", 200) + "  ", Slug: "acme"}},
		{"uppercase email", &invitev1.DraftInviteRequest{OrgId: goodID, Email: "  Dina@Example.COM "}},
		{"unicode email", &invitev1.DraftInviteRequest{OrgId: goodID, Email: "dïna@exämple.com"}},
		{"dotless email", &invitev1.DraftInviteRequest{OrgId: goodID, Email: "dina@localhost"}},
		{"domain-literal email", &invitev1.DraftInviteRequest{OrgId: goodID, Email: "dina@[1.2.3.4]"}},
		{"254-character email", &invitev1.DraftInviteRequest{OrgId: goodID, Email: strings.Repeat("a", 242) + "@example.com"}},
		{"each role", &invitev1.CreateInviteRequest{OrgId: goodID, Email: "a@b.c", Role: "admin"}},
		{"org key", &apikeyv1.CreateAPIKeyRequest{OrgId: goodID, Kind: "org", Name: " ci ", Scopes: []string{"agent:read", "agent:read"}, ProjectIds: []string{goodID}, ExpiresAt: future}},
		{"data plane key", &apikeyv1.CreateAPIKeyRequest{OrgId: goodID, Kind: "org", Name: "integrator", Scopes: []string{"run:create", "run:read", "thread:read"}, ProjectIds: []string{goodID}, ExpiresAt: future}},
		{"project key", &apikeyv1.CreateAPIKeyRequest{OrgId: goodID, ProjectId: goodID, Kind: "project", Name: strings.Repeat("k", 100), ResourceIds: []string{goodID}, ExpiresAt: future}},
		{"bare hint", &apikeyv1.RevokeAPIKeyRequest{OrgId: goodID, Hint: "a_9-"}},
		{"hint as shown", &apikeyv1.RevokeAPIKeyRequest{OrgId: goodID, Hint: " …...Zz09 "}},
		{"hint with dots", &apikeyv1.RevokeAPIKeyRequest{OrgId: goodID, Hint: "...Zz09"}},
		{"blank profile name clears it", &authv1.UpdateProfileRequest{Name: "   "}},
		{"256-character password", &authv1.ChangePasswordRequest{CurrentPassword: "x", NewPassword: strings.Repeat("ü", 256)}},
		{"12-character password counted in runes", &authv1.ChangePasswordRequest{CurrentPassword: "x", NewPassword: strings.Repeat("ü", 12)}},
		{"common password is the domain's", &authv1.ChangePasswordRequest{CurrentPassword: "x", NewPassword: "password1234"}},
		{"padded description", &agentv1.UpdateAgentRequest{Id: goodID, Name: "Bot", Description: " " + strings.Repeat("d", 2000) + " "}},
		{"model provider", newProviderRequest()},
		{"runs of an agent", &threadv1.ListRunsRequest{AgentId: goodID, ProjectId: goodID}},
		{"mcp server", newMCPRequest()},
		{"channel connection", newChannelRequest()},
		{"channel connection on a private http GOpenWA with a path", withChannel(func(r *channelv1.CreateConnectionRequest) { r.BaseUrl = "http://10.0.0.5:8080/openwa" })},
		{"channel update keeping the key", &channelv1.UpdateConnectionRequest{Id: goodID, BaseUrl: new("https://wa.example.com"), OpenwaOrg: new("acme"), OpenwaProject: new("main"), DeviceId: new("dev_V1StGXR8Z5jdHi6B")}},
		{"channel update of the switch only", &channelv1.UpdateConnectionRequest{Id: goodID, Enabled: new(false)}},
		{"channel approval prompt with its preview", &channelv1.UpdateConnectionRequest{Id: goodID, ApprovalPrompt: new("{preview}\n\nBalas YA atau TIDAK")}},
		{"channel list for one agent", &channelv1.ListConnectionsRequest{ProjectId: goodID, AgentId: goodID}},
		{"mcp server without auth", withMCP(func(r *mcpserverv1.CreateMcpServerRequest) {
			r.AuthKind, r.AuthHeader, r.AuthValue = mcpserverv1.McpServerAuthKind_MCP_SERVER_AUTH_KIND_NONE, "", ""
		})},
		{"mcp server update keeping the value", &mcpserverv1.UpdateMcpServerRequest{Id: goodID, Url: "https://e.com/mcp", AuthKind: mcpserverv1.McpServerAuthKind_MCP_SERVER_AUTH_KIND_BEARER, TimeoutMs: 20000}},
		{"model provider update keeping the key", &modelproviderv1.UpdateModelProviderRequest{Id: goodID, Name: "p", Kind: openAICompatible, BaseUrl: "https://e.com/v1", Models: []*modelproviderv1.Model{{Id: "org/model:v1.2"}}}},
		{"webhook url url.Parse accepts", &webhookv1.CreateWebhookRequest{OrgId: goodID, ProjectId: goodID, Url: " HTTPS://example.com/a b/ü ", EventTypes: []string{"agent.created"}}},
		{"duplicate events are the domain's", &webhookv1.UpdateWebhookRequest{OrgId: goodID, ProjectId: goodID, Id: goodID, Url: "http://[::1]:8080/x", EventTypes: []string{"agent.created", "agent.created"}}},
		{"any delivery limit", &webhookv1.ListWebhookDeliveriesRequest{OrgId: goodID, ProjectId: goodID, Id: goodID, Limit: -5}},
		{"threads of every agent", &threadv1.ListThreadsRequest{ProjectId: goodID}},
		{"threads of one agent, a full page", &threadv1.ListThreadsRequest{ProjectId: goodID, AgentId: goodID, PageToken: "opaque", PageSize: 200}},
		{"messages after a seq", &threadv1.ListThreadMessagesRequest{ThreadId: goodID, AfterSeq: 7, Limit: 200}},
		{"messages before a seq", &threadv1.ListThreadMessagesRequest{ThreadId: goodID, BeforeSeq: 7, Limit: 50}},
		{"cancel a run", &threadv1.CancelRunRequest{RunId: goodID}},
		{"webhook description of 200", &webhookv1.CreateWebhookRequest{OrgId: goodID, ProjectId: goodID, Url: "https://e.com", Description: strings.Repeat("ß", 200), EventTypes: []string{"member.added"}}},
		{"empty slug on create mints one", &orgv1.CreateOrgRequest{Name: "Acme"}},
		{"shortest slug", &projectv1.CreateProjectRequest{OrgId: goodID, Name: "Web", Slug: "a-1"}},
		{"longest slug", &agentv1.CreateAgentRequest{OrgId: goodID, ProjectId: goodID, Name: "Bot", Slug: strings.Repeat("a", 64)}},
		{"reserved slug is the domain's", &orgv1.UpdateOrgRequest{Id: goodID, Name: "Acme", Slug: "new"}},
		{"a free search provider", &webtoolv1.SetWebSearchProviderRequest{ProjectId: goodID, Kind: webtoolv1.WebSearchProviderKind_WEB_SEARCH_PROVIDER_KIND_BRAVE, PricePerCallMicros: proto.Int64(0)}},
		{"tavily is the domain's", &webtoolv1.SetWebSearchProviderRequest{ProjectId: goodID, Kind: webtoolv1.WebSearchProviderKind_WEB_SEARCH_PROVIDER_KIND_TAVILY, ApiKey: new("k"), PricePerCallMicros: proto.Int64(5000)}},
		{"web tools at their limits", webDraft(&agentv1.WebTools{TimeoutMs: 30000, MaxCallsPerTurn: 50, HttpHosts: hosts(50), RequestHeaders: hosts(20)})},
		{"web tools with the recommended values", webDraft(&agentv1.WebTools{Search: true, TimeoutMs: 0})},
		{"a secret for an authorization header", &webtoolv1.SetHTTPSecretRequest{ProjectId: goodID, Host: "api.example.com", Header: "Authorization", Value: strings.Repeat("v", 4096)}},
	}
	for _, tt := range accepted {
		t.Run(tt.name, func(t *testing.T) {
			assert.NoError(t, v.Validate(tt.msg))
		})
	}
}

func TestRequestRules_Refuse(t *testing.T) {
	v := newTestValidator(t)
	future := timestamppb.New(time.Now().Add(time.Hour))
	refused := []ruleCase{
		{"approvals in an unknown status", &approvalv1.ListApprovalsRequest{ProjectId: goodID, Status: "executing"}, "status", apperror.FieldNotAllowed},
		{"approvals without a project", &approvalv1.ListApprovalsRequest{}, "project_id", apperror.FieldRequired},
		{"an approval by uuid", &approvalv1.GetApprovalRequest{Id: "4b0b0a0e-1d2c-4f7a-9a6b-1f0e2d3c4b5a"}, "id", apperror.FieldInvalidFormat},
		{"a decision without an id", &approvalv1.DecideApprovalRequest{Approved: true}, "id", apperror.FieldRequired},
		{"a 4001-character reason", &approvalv1.DecideApprovalRequest{Id: goodID, Text: strings.Repeat("é", 4001)}, "text", apperror.FieldTooLong},
		{"free_when with 9 conditions", freeWhen(func(c []*agentv1.FreeCondition) []*agentv1.FreeCondition {
			for range 8 {
				c = append(c, &agentv1.FreeCondition{Arg: "a", Absent: true})
			}
			return c
		}), "config.mcp_servers[0].tools[0].free_when", apperror.FieldTooMany},
		{"free_when arg with a dash", freeWhen(func(c []*agentv1.FreeCondition) []*agentv1.FreeCondition {
			c[0].Arg = "dry-run"
			return c
		}), "config.mcp_servers[0].tools[0].free_when[0].arg", apperror.FieldInvalidFormat},
		{"free_when arg of 65", freeWhen(func(c []*agentv1.FreeCondition) []*agentv1.FreeCondition {
			c[0].Arg = "a" + strings.Repeat("b", 64)
			return c
		}), "config.mcp_servers[0].tools[0].free_when[0].arg", apperror.FieldInvalidFormat},
		{"free_when with 17 values", freeWhen(func(c []*agentv1.FreeCondition) []*agentv1.FreeCondition {
			c[0].Values = slices.Repeat([]string{"1"}, 17)
			return c
		}), "config.mcp_servers[0].tools[0].free_when[0].values", apperror.FieldTooMany},
		{"a 257-byte free_when value", freeWhen(func(c []*agentv1.FreeCondition) []*agentv1.FreeCondition {
			c[0].Values = []string{`"` + strings.Repeat("x", 255) + `"`}
			return c
		}), "config.mcp_servers[0].tools[0].free_when[0].values[0]", apperror.FieldTooLong},
		{"an empty free_when value", freeWhen(func(c []*agentv1.FreeCondition) []*agentv1.FreeCondition {
			c[0].Values = []string{""}
			return c
		}), "config.mcp_servers[0].tools[0].free_when[0].values[0]", apperror.FieldTooShort},
		{"missing id", &orgv1.GetOrgRequest{}, "id", apperror.FieldRequired},
		{"short id", &orgv1.GetOrgRequest{Id: "abc"}, "id", apperror.FieldInvalidFormat},
		{"uuid id", &orgv1.GetOrgRequest{Id: "4b0b0a0e-1d2c-4f7a-9a6b-1f0e2d3c4b5a"}, "id", apperror.FieldInvalidFormat},
		{"id outside the alphabet", &projectv1.GetProjectRequest{Id: "abcdefghjkmnpqrstuv-_"}, "id", apperror.FieldInvalidFormat},
		{"blank org id", &invitev1.ListInvitesRequest{OrgId: "   "}, "org_id", apperror.FieldInvalidFormat},
		{"missing org id", &invitev1.ListInvitesRequest{}, "org_id", apperror.FieldRequired},
		{"missing invite id", &invitev1.RevokeInviteRequest{OrgId: goodID}, "invite_id", apperror.FieldRequired},
		{"missing name", &projectv1.CreateProjectRequest{OrgId: goodID}, "name", apperror.FieldRequired},
		{"blank name", &agentv1.CreateAgentRequest{OrgId: goodID, ProjectId: goodID, Name: " \t "}, "name", apperror.FieldRequired},
		{"201-character name", &orgv1.UpdateOrgRequest{Id: goodID, Name: strings.Repeat("a", 201), Slug: "acme"}, "name", apperror.FieldTooLong},
		{"missing email", &invitev1.DraftInviteRequest{OrgId: goodID}, "email", apperror.FieldRequired},
		{"not an email", &invitev1.DraftInviteRequest{OrgId: goodID, Email: "dina"}, "email", apperror.FieldInvalidFormat},
		{"spaced email", &invitev1.DraftInviteRequest{OrgId: goodID, Email: "di na@x.io"}, "email", apperror.FieldInvalidFormat},
		{"255-character email", &invitev1.DraftInviteRequest{OrgId: goodID, Email: strings.Repeat("a", 243) + "@example.com"}, "email", apperror.FieldTooLong},
		{"unknown role", &memberv1.SetMemberRoleRequest{OrgId: goodID, UserId: goodID, Role: "Owner"}, "role", apperror.FieldNotAllowed},
		{"missing role", &invitev1.CreateInviteRequest{OrgId: goodID, Email: "a@b.c"}, "role", apperror.FieldRequired},
		{"scope with no action", &apikeyv1.CreateAPIKeyRequest{OrgId: goodID, Kind: "org", Name: "ci", Scopes: []string{"run"}, ExpiresAt: future}, "scopes[0]", apperror.FieldInvalidFormat},
		{"unknown kind", &apikeyv1.CreateAPIKeyRequest{OrgId: goodID, Kind: "admin", Name: "ci", ExpiresAt: future}, "kind", apperror.FieldNotAllowed},
		{"blank key name", &apikeyv1.CreateAPIKeyRequest{OrgId: goodID, Kind: "org", Name: "  ", ExpiresAt: future}, "name", apperror.FieldRequired},
		{"101-character key name", &apikeyv1.CreateAPIKeyRequest{OrgId: goodID, Kind: "org", Name: strings.Repeat("k", 101), ExpiresAt: future}, "name", apperror.FieldTooLong},
		{"scope shape", &apikeyv1.CreateAPIKeyRequest{OrgId: goodID, Kind: "org", Name: "ci", Scopes: []string{"agent:*"}, ExpiresAt: future}, "scopes[0]", apperror.FieldInvalidFormat},
		{"project ids are public ids", &apikeyv1.CreateAPIKeyRequest{OrgId: goodID, Kind: "org", Name: "ci", ProjectIds: []string{goodID, "x"}, ExpiresAt: future}, "project_ids[1]", apperror.FieldInvalidFormat},
		{"missing expiry", &apikeyv1.CreateAPIKeyRequest{OrgId: goodID, Kind: "org", Name: "ci"}, "expires_at", apperror.FieldRequired},
		{"hint shape", &apikeyv1.RevokeAPIKeyRequest{OrgId: goodID, Hint: "abcde"}, "hint", apperror.FieldInvalidFormat},
		{"201-character profile name", &authv1.UpdateProfileRequest{Name: strings.Repeat("n", 201)}, "name", apperror.FieldTooLong},
		{"missing current password", &authv1.ChangePasswordRequest{NewPassword: "a long enough one"}, "current_password", apperror.FieldRequired},
		{"257-character password", &authv1.ChangePasswordRequest{CurrentPassword: "x", NewPassword: strings.Repeat("p", 257)}, "new_password", apperror.FieldTooLong},
		{"2001-character description", &agentv1.CreateAgentRequest{OrgId: goodID, ProjectId: goodID, Name: "Bot", Description: strings.Repeat("d", 2001)}, "description", apperror.FieldTooLong},
		{"missing url", &webhookv1.CreateWebhookRequest{OrgId: goodID, ProjectId: goodID, EventTypes: []string{"agent.created"}}, "url", apperror.FieldRequired},
		{"relative url", &webhookv1.CreateWebhookRequest{OrgId: goodID, ProjectId: goodID, Url: "/hook", EventTypes: []string{"agent.created"}}, "url", apperror.FieldInvalidFormat},
		{"url without host", &webhookv1.CreateWebhookRequest{OrgId: goodID, ProjectId: goodID, Url: "https:///x", EventTypes: []string{"agent.created"}}, "url", apperror.FieldInvalidFormat},
		{"2049-character url", &webhookv1.CreateWebhookRequest{OrgId: goodID, ProjectId: goodID, Url: "https://e.com/" + strings.Repeat("u", 2035), EventTypes: []string{"agent.created"}}, "url", apperror.FieldTooLong},
		{"201-character webhook description", &webhookv1.CreateWebhookRequest{OrgId: goodID, ProjectId: goodID, Url: "https://e.com", Description: strings.Repeat("d", 201), EventTypes: []string{"agent.created"}}, "description", apperror.FieldTooLong},
		{"no event types", &webhookv1.CreateWebhookRequest{OrgId: goodID, ProjectId: goodID, Url: "https://e.com"}, "event_types", apperror.FieldRequired},
		{"event type shape", &webhookv1.UpdateWebhookRequest{OrgId: goodID, ProjectId: goodID, Id: goodID, Url: "https://e.com", EventTypes: []string{"Agent Created"}}, "event_types[0]", apperror.FieldInvalidFormat},
		{"short new password", &authv1.ChangePasswordRequest{CurrentPassword: "x", NewPassword: "short"}, "new_password", apperror.FieldTooShort},
		{"11-character password counted in runes", &authv1.ChangePasswordRequest{CurrentPassword: "x", NewPassword: strings.Repeat("ü", 11)}, "new_password", apperror.FieldTooShort},
		{"slug outside the alphabet", &orgv1.UpdateOrgRequest{Id: goodID, Name: "Acme", Slug: "NOT A SLUG"}, "slug", apperror.FieldInvalidFormat},
		{"slug ending in a dash", &projectv1.UpdateProjectRequest{Id: goodID, Name: "Web", Slug: "web-"}, "slug", apperror.FieldInvalidFormat},
		{"padded slug", &orgv1.CreateOrgRequest{Name: "Acme", Slug: " acme "}, "slug", apperror.FieldInvalidFormat},
		{"2-character slug", &projectv1.CreateProjectRequest{OrgId: goodID, Name: "Web", Slug: "ab"}, "slug", apperror.FieldTooShort},
		{"65-character slug", &agentv1.CreateAgentRequest{OrgId: goodID, ProjectId: goodID, Name: "Bot", Slug: strings.Repeat("a", 65)}, "slug", apperror.FieldTooLong},
		{"missing slug on update", &orgv1.UpdateOrgRequest{Id: goodID, Name: "Acme"}, "slug", apperror.FieldRequired},
		{"missing provider org", withProvider(func(r *modelproviderv1.CreateModelProviderRequest) { r.OrgId = "" }), "org_id", apperror.FieldRequired},
		{"missing provider kind", withProvider(func(r *modelproviderv1.CreateModelProviderRequest) { r.Kind = 0 }), "kind", apperror.FieldRequired},
		{"unknown provider kind", withProvider(func(r *modelproviderv1.CreateModelProviderRequest) { r.Kind = 99 }), "kind", apperror.FieldNotAllowed},
		{"relative base url", withProvider(func(r *modelproviderv1.CreateModelProviderRequest) { r.BaseUrl = "/v1" }), "base_url", apperror.FieldInvalidFormat},
		{"2049-character base url", withProvider(func(r *modelproviderv1.CreateModelProviderRequest) {
			r.BaseUrl = "https://e.com/" + strings.Repeat("u", 2035)
		}), "base_url", apperror.FieldTooLong},
		{"missing api key", withProvider(func(r *modelproviderv1.CreateModelProviderRequest) { r.ApiKey = "" }), "api_key", apperror.FieldRequired},
		{"513-character api key", withProvider(func(r *modelproviderv1.CreateModelProviderRequest) { r.ApiKey = strings.Repeat("k", 513) }), "api_key", apperror.FieldTooLong},
		{"no models", withProvider(func(r *modelproviderv1.CreateModelProviderRequest) { r.Models = nil }), "models", apperror.FieldRequired},
		{"65 models", withProvider(func(r *modelproviderv1.CreateModelProviderRequest) { r.Models = manyModels(65) }), "models", apperror.FieldTooMany},
		{"duplicate model ids", withProvider(func(r *modelproviderv1.CreateModelProviderRequest) {
			r.Models = []*modelproviderv1.Model{{Id: "a"}, {Id: "a"}}
		}), "models", apperror.FieldInvalid},
		{"model id shape", withProvider(func(r *modelproviderv1.CreateModelProviderRequest) { r.Models[0].Id = "bad id" }), "models[0].id", apperror.FieldInvalidFormat},
		{"129-character model id", withProvider(func(r *modelproviderv1.CreateModelProviderRequest) { r.Models[0].Id = strings.Repeat("m", 129) }), "models[0].id", apperror.FieldTooLong},
		{"negative price", withProvider(func(r *modelproviderv1.CreateModelProviderRequest) {
			r.Models[0].Prices = &modelproviderv1.ModelPrices{OutputMicros: -1}
		}), "models[0].prices.output_micros", apperror.FieldInvalid},
		{"empty api key on update", &modelproviderv1.UpdateModelProviderRequest{Id: goodID, Name: "p", Kind: openAICompatible, BaseUrl: "https://e.com", ApiKey: new(string), Models: []*modelproviderv1.Model{{Id: "m"}}}, "api_key", apperror.FieldTooShort},
		{"mcp server name with an underscore", withMCP(func(r *mcpserverv1.CreateMcpServerRequest) { r.Name = "my_server" }), "name", apperror.FieldInvalidFormat},
		{"33-character mcp server name", withMCP(func(r *mcpserverv1.CreateMcpServerRequest) { r.Name = strings.Repeat("a", 33) }), "name", apperror.FieldInvalidFormat},
		{"missing mcp server org", withMCP(func(r *mcpserverv1.CreateMcpServerRequest) { r.OrgId = "" }), "org_id", apperror.FieldRequired},
		{"missing mcp auth kind", withMCP(func(r *mcpserverv1.CreateMcpServerRequest) { r.AuthKind = 0 }), "auth_kind", apperror.FieldRequired},
		{"channel url with a query", withChannel(func(r *channelv1.CreateConnectionRequest) { r.BaseUrl = "https://wa.example.com/?x=1" }), "base_url", apperror.FieldInvalidFormat},
		{"channel url not http", withChannel(func(r *channelv1.CreateConnectionRequest) { r.BaseUrl = "ftp://wa.example.com" }), "base_url", apperror.FieldInvalidFormat},
		{"2049-character channel url", withChannel(func(r *channelv1.CreateConnectionRequest) { r.BaseUrl = "https://e.com/" + strings.Repeat("u", 2035) }), "base_url", apperror.FieldTooLong},
		{"channel device id not GOpenWA's", withChannel(func(r *channelv1.CreateConnectionRequest) { r.DeviceId = "device-1" }), "device_id", apperror.FieldInvalidFormat},
		{"missing channel device key", withChannel(func(r *channelv1.CreateConnectionRequest) { r.DeviceKey = "" }), "device_key", apperror.FieldRequired},
		{"missing channel agent", withChannel(func(r *channelv1.CreateConnectionRequest) { r.AgentId = "" }), "agent_id", apperror.FieldRequired},
		{"1001-character set reply", withChannel(func(r *channelv1.CreateConnectionRequest) { r.ReplyVoice = strings.Repeat("v", 1001) }), "reply_voice", apperror.FieldTooLong},
		{"quiet window over 10 s", withChannel(func(r *channelv1.CreateConnectionRequest) { r.QuietWindowMs = new(int32(10001)) }), "quiet_window_ms", apperror.FieldInvalid},
		{"empty device key on update", &channelv1.UpdateConnectionRequest{Id: goodID, DeviceKey: new(string)}, "device_key", apperror.FieldTooShort},
		{"approval prompt without its preview", &channelv1.UpdateConnectionRequest{Id: goodID, ApprovalPrompt: new("Reply YES or NO")}, "approval_prompt", apperror.FieldInvalidFormat},
		{"empty base url on update", &channelv1.UpdateConnectionRequest{Id: goodID, BaseUrl: new("")}, "base_url", apperror.FieldInvalidFormat},
		{"empty openwa org on update", &channelv1.UpdateConnectionRequest{Id: goodID, OpenwaOrg: new("")}, "openwa_org", apperror.FieldTooShort},
		{"empty openwa project on update", &channelv1.UpdateConnectionRequest{Id: goodID, OpenwaProject: new("")}, "openwa_project", apperror.FieldTooShort},
		{"empty device id on update", &channelv1.UpdateConnectionRequest{Id: goodID, DeviceId: new("")}, "device_id", apperror.FieldInvalidFormat},
		{"bad device id on update", &channelv1.UpdateConnectionRequest{Id: goodID, DeviceId: new("device-1")}, "device_id", apperror.FieldInvalidFormat},
		{"missing signing secret", &channelv1.SetConnectionSecretRequest{Id: goodID, DropPrevious: true}, "signing_secret", apperror.FieldRequired},
		{"513-character signing secret", &channelv1.SetConnectionSecretRequest{Id: goodID, SigningSecret: strings.Repeat("s", 513)}, "signing_secret", apperror.FieldTooLong},
		{"relative mcp url", withMCP(func(r *mcpserverv1.CreateMcpServerRequest) { r.Url = "/mcp" }), "url", apperror.FieldInvalidFormat},
		{"2049-character mcp url", withMCP(func(r *mcpserverv1.CreateMcpServerRequest) { r.Url = "https://e.com/" + strings.Repeat("u", 2035) }), "url", apperror.FieldTooLong},
		{"timeout 999", withMCP(func(r *mcpserverv1.CreateMcpServerRequest) { r.TimeoutMs = 999 }), "timeout_ms", apperror.FieldInvalid},
		{"timeout 20001", withMCP(func(r *mcpserverv1.CreateMcpServerRequest) { r.TimeoutMs = 20001 }), "timeout_ms", apperror.FieldInvalid},
		{"missing thread project", &threadv1.ListThreadsRequest{}, "project_id", apperror.FieldRequired},
		{"agent filter not a public id", &threadv1.ListThreadsRequest{ProjectId: goodID, AgentId: "agent-1"}, "agent_id", apperror.FieldInvalidFormat},
		{"201 threads a page", &threadv1.ListThreadsRequest{ProjectId: goodID, PageSize: 201}, "page_size", apperror.FieldInvalid},
		{"257-character page token", &threadv1.ListRunsRequest{ThreadId: goodID, PageToken: strings.Repeat("t", 257)}, "page_token", apperror.FieldTooLong},
		{"runs of an agent without its project", &threadv1.ListRunsRequest{AgentId: goodID}, "project_id", apperror.FieldInvalid},
		{"runs of nothing", &threadv1.ListRunsRequest{}, "project_id", apperror.FieldInvalid},
		{"negative after seq", &threadv1.ListThreadMessagesRequest{ThreadId: goodID, AfterSeq: -1}, "after_seq", apperror.FieldInvalid},
		{"negative before seq", &threadv1.ListThreadMessagesRequest{ThreadId: goodID, BeforeSeq: -1}, "before_seq", apperror.FieldInvalid},
		{"after and before seq", &threadv1.ListThreadMessagesRequest{ThreadId: goodID, AfterSeq: 2, BeforeSeq: 9}, "before_seq", apperror.FieldInvalid},
		{"run id a uuid", &threadv1.GetRunRequest{RunId: "0d7c4e0e-8f8a-4a43-9b51-2f1b6f0a9c11"}, "run_id", apperror.FieldInvalidFormat},
		{"missing run to cancel", &threadv1.CancelRunRequest{}, "run_id", apperror.FieldRequired},
		{"missing thread", &threadv1.GetThreadRequest{}, "thread_id", apperror.FieldRequired},
		{"129-character header name", withMCP(func(r *mcpserverv1.CreateMcpServerRequest) { r.AuthHeader = strings.Repeat("h", 129) }), "auth_header", apperror.FieldTooLong},
		{"4097-character auth value", withMCP(func(r *mcpserverv1.CreateMcpServerRequest) { r.AuthValue = strings.Repeat("v", 4097) }), "auth_value", apperror.FieldTooLong},
		{"empty auth value on update", &mcpserverv1.UpdateMcpServerRequest{Id: goodID, Url: "https://e.com", AuthKind: mcpserverv1.McpServerAuthKind_MCP_SERVER_AUTH_KIND_BEARER, AuthValue: new(string), TimeoutMs: 5000}, "auth_value", apperror.FieldTooShort},
		{"delivery id", &webhookv1.RetryWebhookDeliveryRequest{OrgId: goodID, ProjectId: goodID, Id: goodID, DeliveryId: "x"}, "delivery_id", apperror.FieldInvalidFormat},
		{"web timeout below 1000", webDraft(&agentv1.WebTools{TimeoutMs: 999}), "config.web.timeout_ms", apperror.FieldInvalid},
		{"web timeout above 30000", webDraft(&agentv1.WebTools{TimeoutMs: 30001}), "config.web.timeout_ms", apperror.FieldInvalid},
		{"51 web calls per turn", webDraft(&agentv1.WebTools{MaxCallsPerTurn: 51}), "config.web.max_calls_per_turn", apperror.FieldInvalid},
		{"51 http hosts", webDraft(&agentv1.WebTools{HttpHosts: hosts(51)}), "config.web.http_hosts", apperror.FieldTooMany},
		{"21 request headers", webDraft(&agentv1.WebTools{RequestHeaders: hosts(21)}), "config.web.request_headers", apperror.FieldTooMany},
		{"a duplicate fetch domain", webDraft(&agentv1.WebTools{FetchAllowDomains: []string{"a.example", "a.example"}}), "config.web.fetch_allow_domains", apperror.FieldInvalid},
		{"search provider without a price", &webtoolv1.SetWebSearchProviderRequest{ProjectId: goodID, Kind: webtoolv1.WebSearchProviderKind_WEB_SEARCH_PROVIDER_KIND_BRAVE}, "price_per_call_micros", apperror.FieldRequired},
		{"negative search price", &webtoolv1.SetWebSearchProviderRequest{ProjectId: goodID, Kind: webtoolv1.WebSearchProviderKind_WEB_SEARCH_PROVIDER_KIND_BRAVE, PricePerCallMicros: proto.Int64(-1)}, "price_per_call_micros", apperror.FieldInvalid},
		{"unspecified search kind", &webtoolv1.SetWebSearchProviderRequest{ProjectId: goodID, PricePerCallMicros: proto.Int64(0)}, "kind", apperror.FieldRequired},
		{"empty search key", &webtoolv1.SetWebSearchProviderRequest{ProjectId: goodID, Kind: webtoolv1.WebSearchProviderKind_WEB_SEARCH_PROVIDER_KIND_EXA, ApiKey: new(""), PricePerCallMicros: proto.Int64(0)}, "api_key", apperror.FieldTooShort},
		{"uppercase secret host", &webtoolv1.SetHTTPSecretRequest{ProjectId: goodID, Host: "API.example.com", Header: "x-api-key", Value: "v"}, "host", apperror.FieldInvalidFormat},
		{"secret header with a space", &webtoolv1.SetHTTPSecretRequest{ProjectId: goodID, Host: "api.example.com", Header: "x api", Value: "v"}, "header", apperror.FieldInvalidFormat},
		{"4097-character secret value", &webtoolv1.SetHTTPSecretRequest{ProjectId: goodID, Host: "api.example.com", Header: "x-api-key", Value: strings.Repeat("v", 4097)}, "value", apperror.FieldTooLong},
		{"secret without a value", &webtoolv1.SetHTTPSecretRequest{ProjectId: goodID, Host: "api.example.com", Header: "x-api-key"}, "value", apperror.FieldRequired},
	}
	for _, tt := range refused {
		t.Run(tt.name, func(t *testing.T) {
			ae, ok := apperror.AsAppError(v.Validate(tt.msg))
			require.True(t, ok, "want a refusal")
			assert.Contains(t, ae.Violations(), apperror.Violation{Field: tt.field, Reason: tt.reason, Param: paramOf(ae.Violations(), tt.field)})
			assert.Len(t, ae.Violations(), 1, "%v", ae.Violations())
		})
	}
}

const openAICompatible = modelproviderv1.ModelProviderKind_MODEL_PROVIDER_KIND_OPENAI_COMPATIBLE

func newProviderRequest() *modelproviderv1.CreateModelProviderRequest {
	return &modelproviderv1.CreateModelProviderRequest{
		OrgId: goodID, ProjectId: goodID, Name: "openrouter", Kind: openAICompatible, BaseUrl: "https://openrouter.ai/api/v1", ApiKey: "sk-x",
		Models: []*modelproviderv1.Model{{Id: "gpt-4o", Vision: true, Prices: &modelproviderv1.ModelPrices{InputMicros: 1}}, {Id: "llama-3"}},
	}
}

func newMCPRequest() *mcpserverv1.CreateMcpServerRequest {
	return &mcpserverv1.CreateMcpServerRequest{
		OrgId: goodID, ProjectId: goodID, Name: "yasaku-2", Url: "https://yasaku.example.com/mcp",
		AuthKind: mcpserverv1.McpServerAuthKind_MCP_SERVER_AUTH_KIND_HEADER, AuthHeader: "X-Api-Key", AuthValue: "v", TimeoutMs: 1000,
	}
}

func newChannelRequest() *channelv1.CreateConnectionRequest {
	return &channelv1.CreateConnectionRequest{
		ProjectId: goodID, AgentId: goodID, BaseUrl: "https://wa.example.com", OpenwaOrg: "acme", OpenwaProject: "main",
		DeviceId: "dev_V1StGXR8Z5jdHi6B", DeviceKey: "owk_device", QuietWindowMs: new(int32(0)),
	}
}

func withChannel(edit func(*channelv1.CreateConnectionRequest)) *channelv1.CreateConnectionRequest {
	r := newChannelRequest()
	edit(r)
	return r
}

func withMCP(edit func(*mcpserverv1.CreateMcpServerRequest)) *mcpserverv1.CreateMcpServerRequest {
	r := newMCPRequest()
	edit(r)
	return r
}

func withProvider(edit func(*modelproviderv1.CreateModelProviderRequest)) *modelproviderv1.CreateModelProviderRequest {
	r := newProviderRequest()
	edit(r)
	return r
}

func manyModels(n int) []*modelproviderv1.Model {
	out := make([]*modelproviderv1.Model, n)
	for i := range out {
		out[i] = &modelproviderv1.Model{Id: "m" + strings.Repeat("x", i)}
	}
	return out
}

func paramOf(vs []apperror.Violation, field string) string {
	for _, v := range vs {
		if v.Field == field {
			return v.Param
		}
	}
	return ""
}

func TestRequestRules_ParamsCarryTheLimit(t *testing.T) {
	v := newTestValidator(t)
	limits := map[string]proto.Message{
		"200":  &orgv1.UpdateOrgRequest{Id: goodID, Name: strings.Repeat("a", 201), Slug: "acme"},
		"254":  &invitev1.DraftInviteRequest{OrgId: goodID, Email: strings.Repeat("a", 243) + "@example.com"},
		"100":  &apikeyv1.CreateAPIKeyRequest{OrgId: goodID, Kind: "org", Name: strings.Repeat("k", 101), ExpiresAt: timestamppb.Now()},
		"2000": &agentv1.CreateAgentRequest{OrgId: goodID, ProjectId: goodID, Name: "Bot", Description: strings.Repeat("d", 2001)},
		"256":  &authv1.ChangePasswordRequest{CurrentPassword: "x", NewPassword: strings.Repeat("p", 257)},
		"12":   &authv1.ChangePasswordRequest{CurrentPassword: "x", NewPassword: "short"},
		"3":    &projectv1.CreateProjectRequest{OrgId: goodID, Name: "Web", Slug: "ab"},
		"64":   &orgv1.UpdateOrgRequest{Id: goodID, Name: "Acme", Slug: strings.Repeat("a", 65)},
	}
	for want, msg := range limits {
		ae, ok := apperror.AsAppError(v.Validate(msg))
		require.True(t, ok, want)
		assert.Equal(t, want, ae.Violations()[0].Param)
	}
}

// SECURITY: oagent.public_id must accept every id nanoid mints, or a real record could never be named.
func TestPublicIDRule_AcceptsEveryMintedID(t *testing.T) {
	v := newTestValidator(t)
	for range 2000 {
		id, err := nanoid.New(21)
		require.NoError(t, err)
		require.NoError(t, v.Validate(&orgv1.GetOrgRequest{Id: id}), id)
	}
	for _, outside := range []string{"0", "1", "i", "l", "o", "I", "L", "O", "-", "_"} {
		ae, ok := apperror.AsAppError(v.Validate(&orgv1.GetOrgRequest{Id: goodID[:20] + outside}))
		require.True(t, ok, outside)
		assert.Equal(t, apperror.FieldInvalidFormat, ae.Violations()[0].Reason, outside)
	}
}

// SECURITY: a message-level rule has no field path of its own; GEN004 must still name the field a client fixes.
func TestEveryMessageRuleNamesAField(t *testing.T) {
	for procedure := range permission.Table() {
		service, method, _ := strings.Cut(strings.TrimPrefix(procedure, "/"), "/")
		desc, err := protoregistry.GlobalFiles.FindDescriptorByName(protoreflect.FullName(service + "." + method))
		require.NoError(t, err, procedure)
		input := desc.(protoreflect.MethodDescriptor).Input()
		opts := input.Options()
		if opts == nil || !proto.HasExtension(opts, validate.E_Message) {
			continue
		}
		rules, _ := proto.GetExtension(opts, validate.E_Message).(*validate.MessageRules)
		for _, cel := range rules.GetCel() {
			field, ok := messageRuleFields[cel.GetId()]
			require.True(t, ok, "%s: message rule %s names no field in messageRuleFields", input.FullName(), cel.GetId())
			assert.NotNil(t, input.Fields().ByName(protoreflect.Name(field)), "%s has no field %s", input.FullName(), field)
		}
		assert.Empty(t, rules.GetOneof(), "%s: a message oneof rule has no single field to name; use a CEL rule", input.FullName())
	}
}

func webDraft(w *agentv1.WebTools) *agentv1.UpdateAgentDraftRequest {
	return &agentv1.UpdateAgentDraftRequest{Id: goodID, Config: &agentv1.AgentConfig{Web: w}}
}

func hosts(n int) []string {
	out := make([]string, n)
	for i := range out {
		out[i] = "h" + strconv.Itoa(i) + ".example.com"
	}
	return out
}

func freeWhen(edit func([]*agentv1.FreeCondition) []*agentv1.FreeCondition) *agentv1.UpdateAgentDraftRequest {
	conds := edit([]*agentv1.FreeCondition{{Arg: "confirm", Values: []string{"false"}, Absent: true}})
	return &agentv1.UpdateAgentDraftRequest{Id: goodID, Config: &agentv1.AgentConfig{McpServers: []*agentv1.McpGrant{{
		ServerId: goodID, Tools: []*agentv1.AgentTool{{Name: "record_expense", RequireApproval: true, FreeWhen: conds}},
	}}}}
}

func TestRules_RoleIDOnlyWithCustom(t *testing.T) {
	v := newTestValidator(t)
	for _, tc := range []ruleCase{
		{"a custom member role without its id", &memberv1.SetMemberRoleRequest{OrgId: goodID, UserId: goodID, Role: "custom"}, "role_id", apperror.FieldInvalid},
		{"a built-in member role with an id", &memberv1.SetMemberRoleRequest{OrgId: goodID, UserId: goodID, Role: "admin", RoleId: goodID}, "role_id", apperror.FieldInvalid},
		{"a custom invite without its id", &invitev1.CreateInviteRequest{OrgId: goodID, Email: "a@b.io", Role: "custom"}, "role_id", apperror.FieldInvalid},
		{"a built-in invite with an id", &invitev1.CreateInviteRequest{OrgId: goodID, Email: "a@b.io", Role: "member", RoleId: goodID}, "role_id", apperror.FieldInvalid},
		{"a role id that is not a public id", &memberv1.SetMemberRoleRequest{OrgId: goodID, UserId: goodID, Role: "custom", RoleId: "x"}, "role_id", apperror.FieldInvalidFormat},
	} {
		t.Run(tc.name, func(t *testing.T) {
			ae, ok := apperror.AsAppError(v.Validate(tc.msg))
			require.True(t, ok, "want a refusal")
			assert.Equal(t, []apperror.Violation{{Field: tc.field, Reason: tc.reason}}, ae.Violations())
		})
	}
	for name, msg := range map[string]proto.Message{
		"custom member":  &memberv1.SetMemberRoleRequest{OrgId: goodID, UserId: goodID, Role: "custom", RoleId: goodID},
		"built-in":       &memberv1.SetMemberRoleRequest{OrgId: goodID, UserId: goodID, Role: "member"},
		"custom invite":  &invitev1.CreateInviteRequest{OrgId: goodID, Email: "a@b.io", Role: "custom", RoleId: goodID},
		"built-in owner": &invitev1.CreateInviteRequest{OrgId: goodID, Email: "a@b.io", Role: "owner"},
	} {
		assert.NoError(t, v.Validate(msg), name)
	}
}
