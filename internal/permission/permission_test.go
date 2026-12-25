package permission

import (
	"slices"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"google.golang.org/protobuf/reflect/protoreflect"

	adminv1 "altalune.id/oagent/gen/go/admin/v1"
	agentv1 "altalune.id/oagent/gen/go/agent/v1"
	"altalune.id/oagent/gen/go/agent/v1/agentv1connect"
	apikeyv1 "altalune.id/oagent/gen/go/apikey/v1"
	approvalv1 "altalune.id/oagent/gen/go/approval/v1"
	authv1 "altalune.id/oagent/gen/go/auth/v1"
	"altalune.id/oagent/gen/go/auth/v1/authv1connect"
	channelv1 "altalune.id/oagent/gen/go/channel/v1"
	enduserv1 "altalune.id/oagent/gen/go/enduser/v1"
	integrationv1 "altalune.id/oagent/gen/go/integration/v1"
	invitev1 "altalune.id/oagent/gen/go/invite/v1"
	"altalune.id/oagent/gen/go/invite/v1/invitev1connect"
	knowledgev1 "altalune.id/oagent/gen/go/knowledge/v1"
	"altalune.id/oagent/gen/go/knowledge/v1/knowledgev1connect"
	mcpserverv1 "altalune.id/oagent/gen/go/mcpserver/v1"
	memberv1 "altalune.id/oagent/gen/go/member/v1"
	memoryv1 "altalune.id/oagent/gen/go/memory/v1"
	"altalune.id/oagent/gen/go/memory/v1/memoryv1connect"
	modelproviderv1 "altalune.id/oagent/gen/go/modelprovider/v1"
	orgv1 "altalune.id/oagent/gen/go/org/v1"
	projectv1 "altalune.id/oagent/gen/go/project/v1"
	rolev1 "altalune.id/oagent/gen/go/role/v1"
	threadv1 "altalune.id/oagent/gen/go/thread/v1"
	webhookv1 "altalune.id/oagent/gen/go/webhook/v1"
	webtoolv1 "altalune.id/oagent/gen/go/webtool/v1"
	widgetv1 "altalune.id/oagent/gen/go/widget/v1"
	"altalune.id/oagent/gen/go/widget/v1/widgetv1connect"
	"altalune.id/oagent/internal/kernel/authz"
	"altalune.id/oagent/internal/org/member"
	"altalune.id/oagent/scope"
)

func allProcedures() []string {
	var out []string
	for _, f := range []protoreflect.FileDescriptor{
		adminv1.File_admin_v1_admin_proto,
		agentv1.File_agent_v1_agent_proto,
		apikeyv1.File_apikey_v1_apikey_proto,
		authv1.File_auth_v1_auth_proto,
		channelv1.File_channel_v1_channel_proto,
		enduserv1.File_enduser_v1_enduser_proto,
		approvalv1.File_approval_v1_approval_proto,
		integrationv1.File_integration_v1_integration_proto,
		invitev1.File_invite_v1_invite_proto,
		knowledgev1.File_knowledge_v1_knowledge_proto,
		memoryv1.File_memory_v1_memory_proto,
		mcpserverv1.File_mcpserver_v1_mcpserver_proto,
		memberv1.File_member_v1_member_proto,
		rolev1.File_role_v1_role_proto,
		modelproviderv1.File_modelprovider_v1_modelprovider_proto,
		orgv1.File_org_v1_org_proto,
		projectv1.File_project_v1_project_proto,
		threadv1.File_thread_v1_thread_proto,
		webhookv1.File_webhook_v1_webhook_proto,
		webtoolv1.File_webtool_v1_webtool_proto,
		widgetv1.File_widget_v1_widget_proto,
	} {
		svcs := f.Services()
		for i := range svcs.Len() {
			s := svcs.Get(i)
			for j := range s.Methods().Len() {
				out = append(out, "/"+string(s.FullName())+"/"+string(s.Methods().Get(j).Name()))
			}
		}
	}
	return out
}

func TestEveryRPCHasAPermission(t *testing.T) {
	procs := allProcedures()
	require.Len(t, procs, 136, "Org 5, Project 5, Agent 8, APIKey 3, Webhook 11, Auth 8, Member 4, Role 4, Invite 7, ModelProvider 5, McpServer 6, Thread 6, Channel 12, EndUser 3, Approval 3, Knowledge 13, Memory 7, WebTool 6, Widget 6, Admin 12, Integration 2")
	table := Table()
	for _, proc := range procs {
		perms := table[proc]
		assert.NotEmpty(t, perms, "%s has no permission", proc)
		for _, perm := range perms {
			if perm == authz.AnyAuthenticated || perm == authz.PersonOnly || perm == authz.StaffOnly {
				assert.Equal(t, perm, perms[0], "%s: %s is the first entry", proc, perm)
				assert.LessOrEqual(t, len(perms), 2, "%s: %s stands alone or with NoToken", proc, perm)
				continue
			}
			if perm == authz.NoToken {
				continue
			}
			assert.True(t, scope.Valid(perm), "%s maps to unknown permission %q", proc, perm)
		}
	}
	assert.Len(t, table, len(procs), "the table names no procedure that does not exist")
}

func TestPermissionTable_Spec15(t *testing.T) {
	table := Table()
	for proc, want := range map[string]string{
		"/org.v1.OrgService/CreateOrg":                               "org:write",
		"/org.v1.OrgService/ListOrgs":                                "org:read",
		"/org.v1.OrgService/UpdateOrg":                               "org:write",
		"/org.v1.OrgService/ListOrgActivity":                         "member:write",
		"/project.v1.ProjectService/UpdateProject":                   "project:write",
		"/project.v1.ProjectService/UpdateProjectEnvironment":        "project:write",
		"/project.v1.ProjectService/ListProjects":                    "project:read",
		"/agent.v1.AgentService/DeleteAgent":                         "agent:write",
		"/agent.v1.AgentService/UpdateAgentDraft":                    "agent:write",
		"/agent.v1.AgentService/ListAgentVersions":                   "agent:read",
		"/agent.v1.AgentService/GetAgent":                            "agent:read",
		"/modelprovider.v1.ModelProviderService/CreateModelProvider": "provider:write",
		"/modelprovider.v1.ModelProviderService/UpdateModelProvider": "provider:write",
		"/modelprovider.v1.ModelProviderService/DeleteModelProvider": "provider:write",
		"/modelprovider.v1.ModelProviderService/GetModelProvider":    "provider:read",
		"/modelprovider.v1.ModelProviderService/ListModelProviders":  "provider:read",
		"/webtool.v1.WebToolService/GetWebSearchProvider":            "provider:read",
		"/webtool.v1.WebToolService/SetWebSearchProvider":            "provider:write",
		"/webtool.v1.WebToolService/DeleteWebSearchProvider":         "provider:write",
		"/webtool.v1.WebToolService/ListHTTPSecrets":                 "provider:read",
		"/webtool.v1.WebToolService/SetHTTPSecret":                   "provider:write",
		"/webtool.v1.WebToolService/DeleteHTTPSecret":                "provider:write",
		"/mcpserver.v1.McpServerService/CreateMcpServer":             "mcpserver:write",
		"/mcpserver.v1.McpServerService/UpdateMcpServer":             "mcpserver:write",
		"/mcpserver.v1.McpServerService/DeleteMcpServer":             "mcpserver:write",
		"/mcpserver.v1.McpServerService/GetMcpServer":                "mcpserver:read",
		"/mcpserver.v1.McpServerService/ListMcpServers":              "mcpserver:read",
		"/mcpserver.v1.McpServerService/ListMcpServerTools":          "mcpserver:read",
		"/channel.v1.ChannelService/CreateConnection":                "channel:write",
		"/channel.v1.ChannelService/UpdateConnection":                "channel:write",
		"/channel.v1.ChannelService/SetConnectionSecret":             "channel:write",
		"/channel.v1.ChannelService/DeleteConnection":                "channel:write",
		"/channel.v1.ChannelService/GetConnection":                   "channel:read",
		"/channel.v1.ChannelService/ListConnections":                 "channel:read",
		"/channel.v1.ChannelService/GetChannelSettings":              "channel:read",
		"/enduser.v1.EndUserService/ListEndUsers":                    "thread:read",
		"/enduser.v1.EndUserService/GetEndUser":                      "thread:read",
		"/enduser.v1.EndUserService/DeleteEndUser":                   "enduser:write",
		"/approval.v1.ApprovalService/ListApprovals":                 "thread:read",
		"/approval.v1.ApprovalService/GetApproval":                   "thread:read",
		"/approval.v1.ApprovalService/DecideApproval":                "approval:decide",
		"/knowledge.v1.KnowledgeService/CreateURLSource":             "knowledge:write",
		"/knowledge.v1.KnowledgeService/CreateUploadSource":          "knowledge:write",
		"/knowledge.v1.KnowledgeService/RefreshKnowledgeSource":      "knowledge:write",
		"/knowledge.v1.KnowledgeService/DeleteKnowledgeSource":       "knowledge:write",
		"/knowledge.v1.KnowledgeService/BeginUpload":                 "knowledge:write",
		"/knowledge.v1.KnowledgeService/CompleteUpload":              "knowledge:write",
		"/knowledge.v1.KnowledgeService/DeleteKnowledgeDocument":     "knowledge:write",
		"/knowledge.v1.KnowledgeService/SetEmbeddingModel":           "knowledge:write",
		"/knowledge.v1.KnowledgeService/TestSearch":                  "knowledge:read",
		"/knowledge.v1.KnowledgeService/ListKnowledgeSources":        "knowledge:read",
		"/knowledge.v1.KnowledgeService/GetKnowledgeSource":          "knowledge:read",
		"/knowledge.v1.KnowledgeService/ListKnowledgeDocuments":      "knowledge:read",
		"/knowledge.v1.KnowledgeService/GetKnowledgeDocument":        "knowledge:read",
		"/thread.v1.ThreadService/ListThreads":                       "thread:read",
		"/thread.v1.ThreadService/GetThread":                         "thread:read",
		"/thread.v1.ThreadService/ListThreadMessages":                "thread:read",
		"/thread.v1.ThreadService/ListRuns":                          "run:read",
		"/thread.v1.ThreadService/GetRun":                            "run:read",
		"/thread.v1.ThreadService/CancelRun":                         "run:create",
		"/webhook.v1.WebhookService/ListWebhookDeliveryAttempts":     "webhook:read",
		"/webhook.v1.WebhookService/RotateWebhookSecret":             "webhook:write",
		"/webhook.v1.WebhookService/RetryFailedWebhookDeliveries":    "webhook:write",
		"/apikey.v1.APIKeyService/ListAPIKeys":                       "apikey:read",
		"/auth.v1.AuthService/Whoami":                                authz.AnyAuthenticated,
		"/member.v1.MemberService/ListMembers":                       "member:read",
		"/member.v1.MemberService/SetMemberRole":                     "member:write",
		"/member.v1.MemberService/RemoveMember":                      "member:write",
		"/role.v1.RoleService/ListRoles":                             "member:read",
		"/role.v1.RoleService/CreateRole":                            "role:write",
		"/role.v1.RoleService/UpdateRole":                            "role:write",
		"/role.v1.RoleService/DeleteRole":                            "role:write",
		"/invite.v1.InviteService/ListInvites":                       "member:read",
		"/invite.v1.InviteService/RevokeInvite":                      "member:write",
		"/invite.v1.InviteService/DraftInvite":                       "member:write",
		"/invite.v1.InviteService/DiscardDraftInvite":                "member:write",
	} {
		assert.Equal(t, []string{want}, table[proc], proc)
	}
	for proc, want := range map[string][]string{
		"/agent.v1.AgentService/PublishAgent":         {"agent:write", authz.NoToken},
		"/apikey.v1.APIKeyService/CreateAPIKey":       {authz.AnyAuthenticated, authz.NoToken},
		"/apikey.v1.APIKeyService/RevokeAPIKey":       {authz.AnyAuthenticated, authz.NoToken},
		"/auth.v1.AuthService/UpdateProfile":          {authz.PersonOnly, authz.NoToken},
		"/auth.v1.AuthService/ChangePassword":         {authz.PersonOnly, authz.NoToken},
		"/auth.v1.AuthService/SignOutEverywhere":      {authz.PersonOnly, authz.NoToken},
		"/auth.v1.AuthService/SetActiveOrg":           {authz.PersonOnly, authz.NoToken},
		"/auth.v1.AuthService/CreateOwnOrg":           {authz.PersonOnly, authz.NoToken},
		"/auth.v1.AuthService/ListMyInvites":          {authz.PersonOnly, authz.NoToken},
		"/auth.v1.AuthService/AcceptMyInvite":         {authz.PersonOnly, authz.NoToken},
		"/member.v1.MemberService/LeaveOrg":           {authz.PersonOnly, authz.NoToken},
		"/invite.v1.InviteService/CreateInvite":       {"member:write", authz.NoToken},
		"/invite.v1.InviteService/ResendInvite":       {"member:write", authz.NoToken},
		"/invite.v1.InviteService/ConfirmDraftInvite": {"member:write", authz.NoToken},
	} {
		assert.Equal(t, want, table[proc], proc)
	}
}

func TestPermission_PersonMarkersCarryNoToken(t *testing.T) {
	for proc, perms := range Table() {
		if proc == authv1connect.AuthServiceWhoamiProcedure {
			continue
		}
		if slices.Contains(perms, authz.PersonOnly) || slices.Contains(perms, authz.AnyAuthenticated) {
			assert.Contains(t, perms, authz.NoToken, proc)
		}
	}
	for _, proc := range []string{
		invitev1connect.InviteServiceCreateInviteProcedure,
		invitev1connect.InviteServiceResendInviteProcedure,
		invitev1connect.InviteServiceConfirmDraftInviteProcedure,
		agentv1connect.AgentServicePublishAgentProcedure,
	} {
		assert.Contains(t, Table()[proc], authz.NoToken, proc)
	}
}

func TestPermissionTable_MembersReadWidgetsAdminsChangeThem(t *testing.T) {
	memberPerms, adminPerms := member.BuiltinPermissions(member.RoleMember), member.BuiltinPermissions(member.RoleAdmin)
	for proc, read := range map[string]bool{
		widgetv1connect.WidgetServiceGetWidgetProcedure:         true,
		widgetv1connect.WidgetServiceGetWidgetUsageProcedure:    true,
		widgetv1connect.WidgetServiceCreateWidgetProcedure:      false,
		widgetv1connect.WidgetServiceUpdateWidgetProcedure:      false,
		widgetv1connect.WidgetServiceDeleteWidgetProcedure:      false,
		widgetv1connect.WidgetServiceEndWidgetSessionsProcedure: false,
	} {
		want := scope.WidgetWrite
		if read {
			want = scope.WidgetRead
		}
		assert.Equal(t, []string{want}, For(proc), proc)
		assert.Equal(t, read, scope.Covers(memberPerms, For(proc)), "member: %s", proc)
		assert.True(t, scope.Covers(adminPerms, For(proc)), "admin: %s", proc)
	}
}

func TestFor(t *testing.T) {
	assert.Equal(t, []string{scope.AgentRead}, For("/agent.v1.AgentService/GetAgent"))
	assert.Nil(t, For("/nope.v1.Nope/Nothing"), "an unknown procedure has no permission, so it is denied")
}

// A member may run a test search; it spends embedding tokens but changes nothing.
func TestTestSearch_AMemberMayRunIt(t *testing.T) {
	perms := For(knowledgev1connect.KnowledgeServiceTestSearchProcedure)
	require.NotEmpty(t, perms)
	assert.True(t, scope.Covers(member.BuiltinPermissions(member.RoleMember), perms))
	assert.False(t, scope.Covers(member.BuiltinPermissions(member.RoleMember), For(knowledgev1connect.KnowledgeServiceSetEmbeddingModelProcedure)), "a member still changes nothing")
}

func TestPermissionTable_MembersReadMemoryAdminsErase(t *testing.T) {
	list, del, wipe := For(memoryv1connect.MemoryServiceListMemoriesProcedure), For(memoryv1connect.MemoryServiceDeleteMemoryProcedure),
		For(memoryv1connect.MemoryServiceClearMemoriesProcedure)
	memberPerms, adminPerms := member.BuiltinPermissions(member.RoleMember), member.BuiltinPermissions(member.RoleAdmin)
	assert.True(t, scope.Covers(memberPerms, list), "a member reads what agents remember")
	assert.False(t, scope.Covers(memberPerms, del), "a member never deletes a fact")
	assert.False(t, scope.Covers(memberPerms, wipe), "nor clears a person's facts")
	for _, perms := range [][]string{list, del, wipe} {
		assert.True(t, scope.Covers(adminPerms, perms), "an admin lists, deletes and clears")
	}
	for proc, memberMay := range map[string]bool{
		memoryv1connect.MemoryServiceListMemoryStoresProcedure:  true,
		memoryv1connect.MemoryServiceGetMemoryStoreProcedure:    true,
		memoryv1connect.MemoryServiceCreateMemoryStoreProcedure: false,
		memoryv1connect.MemoryServiceDeleteMemoryStoreProcedure: false,
	} {
		assert.Equal(t, memberMay, scope.Covers(memberPerms, For(proc)), "a member sees stores but never creates or deletes one: %s", proc)
		assert.True(t, scope.Covers(adminPerms, For(proc)), proc)
	}
}

func TestPermissionTable_AdminIsStaffOnly(t *testing.T) {
	methods := adminv1.File_admin_v1_admin_proto.Services().ByName("AdminService").Methods()
	for i := range methods.Len() {
		proc := "/admin.v1.AdminService/" + string(methods.Get(i).Name())
		assert.Equal(t, []string{authz.StaffOnly}, For(proc), proc)
	}
}
