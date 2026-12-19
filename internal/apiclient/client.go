// Package apiclient is the Connect client the CLI uses to reach a remote oagent; it imports no domain package.
package apiclient

import (
	"context"
	"strings"
	"time"

	"connectrpc.com/connect"

	adminv1connect "altalune.id/oagent/gen/go/admin/v1/adminv1connect"
	agentv1connect "altalune.id/oagent/gen/go/agent/v1/agentv1connect"
	apikeyv1connect "altalune.id/oagent/gen/go/apikey/v1/apikeyv1connect"
	approvalv1connect "altalune.id/oagent/gen/go/approval/v1/approvalv1connect"
	authv1connect "altalune.id/oagent/gen/go/auth/v1/authv1connect"
	channelv1connect "altalune.id/oagent/gen/go/channel/v1/channelv1connect"
	enduserv1connect "altalune.id/oagent/gen/go/enduser/v1/enduserv1connect"
	invitev1connect "altalune.id/oagent/gen/go/invite/v1/invitev1connect"
	"altalune.id/oagent/gen/go/knowledge/v1/knowledgev1connect"
	mcpserverv1connect "altalune.id/oagent/gen/go/mcpserver/v1/mcpserverv1connect"
	memberv1connect "altalune.id/oagent/gen/go/member/v1/memberv1connect"
	"altalune.id/oagent/gen/go/memory/v1/memoryv1connect"
	modelproviderv1connect "altalune.id/oagent/gen/go/modelprovider/v1/modelproviderv1connect"
	orgv1connect "altalune.id/oagent/gen/go/org/v1/orgv1connect"
	projectv1connect "altalune.id/oagent/gen/go/project/v1/projectv1connect"
	rolev1connect "altalune.id/oagent/gen/go/role/v1/rolev1connect"
	threadv1connect "altalune.id/oagent/gen/go/thread/v1/threadv1connect"
	webhookv1connect "altalune.id/oagent/gen/go/webhook/v1/webhookv1connect"
	webtoolv1connect "altalune.id/oagent/gen/go/webtool/v1/webtoolv1connect"
	"altalune.id/oagent/httpclient"
	"altalune.id/oagent/internal/kernel/session"
)

// DefaultTimeout bounds every remote CLI request.
const DefaultTimeout = 30 * time.Second

// Credential is what the CLI presents: an API key (Bearer) or a signed session (cookie); at most one is used.
type Credential struct {
	Token   string
	Session string
}

// Client bundles the Connect clients the CLI uses to reach a remote oagent.
type Client struct {
	Org      orgv1connect.OrgServiceClient
	Projects projectv1connect.ProjectServiceClient
	Agents   agentv1connect.AgentServiceClient
	APIKeys  apikeyv1connect.APIKeyServiceClient
	Webhooks webhookv1connect.WebhookServiceClient
	Auth     authv1connect.AuthServiceClient
	Members  memberv1connect.MemberServiceClient
	Roles    rolev1connect.RoleServiceClient
	Invites  invitev1connect.InviteServiceClient

	ModelProviders modelproviderv1connect.ModelProviderServiceClient
	WebTools       webtoolv1connect.WebToolServiceClient
	MCPServers     mcpserverv1connect.McpServerServiceClient
	Channels       channelv1connect.ChannelServiceClient
	EndUsers       enduserv1connect.EndUserServiceClient
	Approvals      approvalv1connect.ApprovalServiceClient
	Knowledge      knowledgev1connect.KnowledgeServiceClient
	Memory         memoryv1connect.MemoryServiceClient
	Admin          adminv1connect.AdminServiceClient
	Threads        threadv1connect.ThreadServiceClient
}

// New points every client at baseURL+"/api"; a token becomes the Bearer header, else a session becomes the cookie.
func New(baseURL string, cred Credential) *Client {
	httpClient := httpclient.New(
		httpclient.WithAllowPrivateHosts(true), // the CLI may legitimately target localhost/private hosts
		httpclient.WithTimeout(DefaultTimeout),
	)
	base := strings.TrimRight(baseURL, "/") + "/api"
	opts := []connect.ClientOption{connect.WithInterceptors(credentialInterceptor(cred))}
	return &Client{
		Org:      orgv1connect.NewOrgServiceClient(httpClient, base, opts...),
		Projects: projectv1connect.NewProjectServiceClient(httpClient, base, opts...),
		Agents:   agentv1connect.NewAgentServiceClient(httpClient, base, opts...),
		APIKeys:  apikeyv1connect.NewAPIKeyServiceClient(httpClient, base, opts...),
		Webhooks: webhookv1connect.NewWebhookServiceClient(httpClient, base, opts...),
		Auth:     authv1connect.NewAuthServiceClient(httpClient, base, opts...),
		Members:  memberv1connect.NewMemberServiceClient(httpClient, base, opts...),
		Roles:    rolev1connect.NewRoleServiceClient(httpClient, base, opts...),
		Invites:  invitev1connect.NewInviteServiceClient(httpClient, base, opts...),

		ModelProviders: modelproviderv1connect.NewModelProviderServiceClient(httpClient, base, opts...),
		WebTools:       webtoolv1connect.NewWebToolServiceClient(httpClient, base, opts...),
		MCPServers:     mcpserverv1connect.NewMcpServerServiceClient(httpClient, base, opts...),
		Channels:       channelv1connect.NewChannelServiceClient(httpClient, base, opts...),
		EndUsers:       enduserv1connect.NewEndUserServiceClient(httpClient, base, opts...),
		Approvals:      approvalv1connect.NewApprovalServiceClient(httpClient, base, opts...),
		Knowledge:      knowledgev1connect.NewKnowledgeServiceClient(httpClient, base, opts...),
		Memory:         memoryv1connect.NewMemoryServiceClient(httpClient, base, opts...),
		Admin:          adminv1connect.NewAdminServiceClient(httpClient, base, opts...),
		Threads:        threadv1connect.NewThreadServiceClient(httpClient, base, opts...),
	}
}

func credentialInterceptor(cred Credential) connect.UnaryInterceptorFunc {
	return func(next connect.UnaryFunc) connect.UnaryFunc {
		return func(ctx context.Context, req connect.AnyRequest) (connect.AnyResponse, error) {
			switch {
			case cred.Token != "":
				req.Header().Set("Authorization", "Bearer "+cred.Token)
			case cred.Session != "":
				req.Header().Set("Cookie", session.CookieName+"="+cred.Session)
			}
			return next(ctx, req)
		}
	}
}
