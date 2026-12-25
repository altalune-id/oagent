// Package controlplane wires the Connect-RPC handlers into an http.Handler.
package controlplane

import (
	"context"
	"fmt"
	"net/http"
	"time"

	"connectrpc.com/connect"

	"altalune.id/oagent/apperror"
	adminv1connect "altalune.id/oagent/gen/go/admin/v1/adminv1connect"
	agentv1connect "altalune.id/oagent/gen/go/agent/v1/agentv1connect"
	apikeyv1connect "altalune.id/oagent/gen/go/apikey/v1/apikeyv1connect"
	approvalv1connect "altalune.id/oagent/gen/go/approval/v1/approvalv1connect"
	authv1connect "altalune.id/oagent/gen/go/auth/v1/authv1connect"
	channelv1connect "altalune.id/oagent/gen/go/channel/v1/channelv1connect"
	enduserv1connect "altalune.id/oagent/gen/go/enduser/v1/enduserv1connect"
	integrationv1connect "altalune.id/oagent/gen/go/integration/v1/integrationv1connect"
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
	"altalune.id/oagent/gen/go/webtool/v1/webtoolv1connect"
	"altalune.id/oagent/gen/go/widget/v1/widgetv1connect"
	"altalune.id/oagent/internal/admin"
	"altalune.id/oagent/internal/agent"
	"altalune.id/oagent/internal/apikey"
	"altalune.id/oagent/internal/approval"
	"altalune.id/oagent/internal/auth"
	"altalune.id/oagent/internal/channel"
	"altalune.id/oagent/internal/enduser"
	"altalune.id/oagent/internal/integration"
	"altalune.id/oagent/internal/kernel/authn"
	"altalune.id/oagent/internal/knowledge"
	"altalune.id/oagent/internal/mcpserver"
	"altalune.id/oagent/internal/memory"
	"altalune.id/oagent/internal/modelprovider"
	"altalune.id/oagent/internal/org"
	"altalune.id/oagent/internal/org/invite"
	"altalune.id/oagent/internal/org/member"
	"altalune.id/oagent/internal/org/role"
	"altalune.id/oagent/internal/project"
	"altalune.id/oagent/internal/run"
	"altalune.id/oagent/internal/user"
	"altalune.id/oagent/internal/webhook"
	"altalune.id/oagent/internal/webtool"
	"altalune.id/oagent/internal/widget"
)

// Options configures the optional parts of the controlplane surface.
type Options struct {
	OpenAPIEnabled   bool
	OpenAPIBasicAuth *BasicAuth
	Authn            authn.InterceptorOptions
	// Validator checks every request after authn; nil uses protovalidate's shared one.
	Validator *Validator
	// RequestDeadline cuts every call but the DeadlineExempt procedures; zero sets none.
	RequestDeadline time.Duration
	DeadlineExempt  []string
}

// Services are the domain services the controlplane exposes.
type Services struct {
	Orgs           *org.Service
	Projects       *project.Service
	Agents         *agent.Service
	APIKeys        *apikey.Service
	Webhooks       *webhook.Service
	ModelProviders *modelprovider.Service
	WebTools       *webtool.Service
	MCPServers     *mcpserver.Service
	// Integrations is the Integrations handler, or nil when the deployment has none.
	Integrations *integration.IntegrationService
	Knowledge    *knowledge.Service
	// Channels is the channel handler, or nil when the deployment has none.
	Channels *channel.ChannelService
	Runs     *run.Service
	// EndUsers names end users for the thread viewer, without their identity values.
	EndUsers run.People
	// People and PeopleActivity serve the end-user read API.
	People         *enduser.Service
	Memory         *memory.Service
	PeopleActivity enduser.Activity
	// Approvals, with its public-id lookups and the label rule, serves the approval API.
	Approvals     *approval.Service
	ApprovalRefs  approval.HandlerRefs
	ApprovalNames approval.Names
	Users         *user.Service
	Members       *member.Service
	Roles         *role.Service
	Invites       *invite.Service
	Auth          *auth.Service
	Admin         *admin.Service
	Refs          Refs
	// Widgets, with its agent lookup, serves the widget API.
	Widgets      *widget.Service
	WidgetAgents widget.Agents
	// Passwords is true when console password sign-in is on.
	Passwords bool
}

// Refs turns the public ids every surface carries into ids and back, for every domain's handler.
type Refs interface {
	invite.OrgIDs
	project.OrgRefs
	agent.Refs
	apikey.Refs
	webhook.Refs
	modelprovider.Refs
	mcpserver.Refs
	knowledge.Refs
	memory.Refs
	widget.Refs
	channel.Refs
	enduser.Refs
	run.Refs
	member.Refs
	role.Refs
	auth.PublicIDs
}

// Server holds the wired Connect handlers.
type Server struct {
	Orgs     *org.Service
	Projects *project.Service
	Agents   *agent.Service
	APIKeys  *apikey.Service
	Webhooks *webhook.Service

	OrgSvc     *org.OrgService
	ProjectSvc *project.ProjectService
	AgentSvc   *agent.AgentService
	APIKeySvc  *apikey.APIKeyService
	WebhookSvc *webhook.WebhookControlPlane
	AuthSvc    *auth.AuthService
	MemberSvc  *member.MemberService
	RoleSvc    *role.RoleService
	InviteSvc  *invite.InviteService

	ModelProviderSvc *modelprovider.ModelProviderService
	WebToolSvc       *webtool.WebToolService
	MCPServerSvc     *mcpserver.McpServerService
	IntegrationSvc   *integration.IntegrationService
	KnowledgeSvc     *knowledge.KnowledgeService
	ChannelSvc       *channel.ChannelService
	EndUserSvc       *enduser.EndUserService
	MemorySvc        *memory.MemoryService
	WidgetSvc        *widget.WidgetService
	ApprovalSvc      *approval.ApprovalService
	ThreadSvc        *run.ThreadService
	AdminSvc         *admin.ControlPlane

	OpenAPIEnabled   bool
	OpenAPIBasicAuth *BasicAuth
	authn            authn.InterceptorOptions
	validator        *Validator
	deadline         time.Duration
	deadlineExempt   []string

	unexpected apperror.UnexpectedFunc
}

// New builds a Server.
func New(svcs Services, unexpected apperror.UnexpectedFunc, opts Options) *Server {
	s := &Server{
		Orgs:             svcs.Orgs,
		Projects:         svcs.Projects,
		Agents:           svcs.Agents,
		APIKeys:          svcs.APIKeys,
		Webhooks:         svcs.Webhooks,
		OrgSvc:           org.NewControlPlane(svcs.Orgs),
		OpenAPIEnabled:   opts.OpenAPIEnabled,
		OpenAPIBasicAuth: opts.OpenAPIBasicAuth,
		authn:            opts.Authn,
		validator:        opts.Validator,
		deadline:         opts.RequestDeadline,
		deadlineExempt:   opts.DeadlineExempt,
		unexpected:       unexpected,
	}
	if svcs.Projects != nil {
		s.ProjectSvc = project.NewControlPlane(svcs.Projects, svcs.Refs)
	}
	if svcs.Agents != nil {
		s.AgentSvc = agent.NewControlPlane(svcs.Agents, svcs.Refs)
	}
	if svcs.APIKeys != nil {
		s.APIKeySvc = apikey.NewControlPlane(svcs.APIKeys, svcs.Refs)
	}
	if svcs.Webhooks != nil {
		s.WebhookSvc = webhook.NewControlPlane(svcs.Webhooks, svcs.Refs)
	}
	if svcs.ModelProviders != nil {
		s.ModelProviderSvc = modelprovider.NewControlPlane(svcs.ModelProviders, svcs.Refs)
	}
	if svcs.WebTools != nil {
		s.WebToolSvc = webtool.NewControlPlane(svcs.WebTools, svcs.Refs)
	}
	if svcs.MCPServers != nil {
		s.MCPServerSvc = mcpserver.NewControlPlane(svcs.MCPServers, svcs.Refs)
	}
	s.IntegrationSvc = svcs.Integrations
	if svcs.Knowledge != nil {
		s.KnowledgeSvc = knowledge.NewControlPlane(svcs.Knowledge, svcs.Refs)
	}
	if svcs.Channels != nil {
		s.ChannelSvc = svcs.Channels
	}
	if svcs.People != nil && svcs.PeopleActivity != nil {
		s.EndUserSvc = enduser.NewControlPlane(svcs.People, svcs.Refs, svcs.PeopleActivity)
	}
	if svcs.Widgets != nil && svcs.WidgetAgents != nil {
		s.WidgetSvc = widget.NewControlPlane(svcs.Widgets, svcs.WidgetAgents, svcs.Refs)
	}
	if svcs.Memory != nil {
		s.MemorySvc = memory.NewControlPlane(svcs.Memory, svcs.Refs)
	}
	if svcs.Approvals != nil && svcs.ApprovalRefs != nil && svcs.ApprovalNames != nil {
		s.ApprovalSvc = approval.NewControlPlane(svcs.Approvals, svcs.ApprovalRefs, svcs.ApprovalNames)
	}
	if svcs.Runs != nil && svcs.EndUsers != nil {
		s.ThreadSvc = run.NewControlPlane(svcs.Runs, svcs.Refs, svcs.EndUsers)
	}
	if svcs.Members != nil {
		s.MemberSvc = member.NewControlPlane(svcs.Members, svcs.Refs)
	}
	if svcs.Roles != nil {
		s.RoleSvc = role.NewControlPlane(svcs.Roles, svcs.Refs)
	}
	if svcs.Invites != nil {
		s.InviteSvc = invite.NewControlPlane(svcs.Invites, svcs.Refs)
	}
	if svcs.Admin != nil {
		s.AdminSvc = admin.NewControlPlane(svcs.Admin)
	}
	if svcs.Orgs != nil && svcs.Projects != nil && svcs.Users != nil {
		s.AuthSvc = auth.NewControlPlane(svcs.Orgs, svcs.Projects, svcs.Users).WithProfiles(svcs.Auth).WithPasswords(svcs.Passwords)
	}
	return s
}

// Handler mounts the Connect handlers and OpenAPI endpoints under basePath+"/api".
func (s *Server) Handler(basePath string) http.Handler {
	inner := http.NewServeMux()
	orgPath, orgHandler := orgv1connect.NewOrgServiceHandler(s.OrgSvc, s.handlerOptions()...)
	inner.Handle(orgPath, orgHandler)
	if s.ProjectSvc != nil {
		projectPath, projectHandler := projectv1connect.NewProjectServiceHandler(s.ProjectSvc, s.handlerOptions()...)
		inner.Handle(projectPath, projectHandler)
	}
	if s.AgentSvc != nil {
		agentPath, agentHandler := agentv1connect.NewAgentServiceHandler(s.AgentSvc, s.handlerOptions()...)
		inner.Handle(agentPath, agentHandler)
	}
	if s.APIKeySvc != nil {
		keyPath, keyHandler := apikeyv1connect.NewAPIKeyServiceHandler(s.APIKeySvc, s.handlerOptions()...)
		inner.Handle(keyPath, keyHandler)
	}
	if s.ModelProviderSvc != nil {
		providerPath, providerHandler := modelproviderv1connect.NewModelProviderServiceHandler(s.ModelProviderSvc, s.handlerOptions()...)
		inner.Handle(providerPath, providerHandler)
	}
	if s.WebToolSvc != nil {
		webToolPath, webToolHandler := webtoolv1connect.NewWebToolServiceHandler(s.WebToolSvc, s.handlerOptions()...)
		inner.Handle(webToolPath, webToolHandler)
	}
	if s.MCPServerSvc != nil {
		mcpPath, mcpHandler := mcpserverv1connect.NewMcpServerServiceHandler(s.MCPServerSvc, s.handlerOptions()...)
		inner.Handle(mcpPath, mcpHandler)
	}
	if s.IntegrationSvc != nil {
		integrationPath, integrationHandler := integrationv1connect.NewIntegrationServiceHandler(s.IntegrationSvc, s.handlerOptions()...)
		inner.Handle(integrationPath, integrationHandler)
	}
	if s.KnowledgeSvc != nil {
		knowledgePath, knowledgeHandler := knowledgev1connect.NewKnowledgeServiceHandler(s.KnowledgeSvc, s.handlerOptions()...)
		inner.Handle(knowledgePath, knowledgeHandler)
	}
	if s.ChannelSvc != nil {
		channelPath, channelHandler := channelv1connect.NewChannelServiceHandler(s.ChannelSvc, s.handlerOptions()...)
		inner.Handle(channelPath, channelHandler)
	}
	if s.EndUserSvc != nil {
		peoplePath, peopleHandler := enduserv1connect.NewEndUserServiceHandler(s.EndUserSvc, s.handlerOptions()...)
		inner.Handle(peoplePath, peopleHandler)
	}
	if s.MemorySvc != nil {
		memoryPath, memoryHandler := memoryv1connect.NewMemoryServiceHandler(s.MemorySvc, s.handlerOptions()...)
		inner.Handle(memoryPath, memoryHandler)
	}
	if s.WidgetSvc != nil {
		widgetPath, widgetHandler := widgetv1connect.NewWidgetServiceHandler(s.WidgetSvc, s.handlerOptions()...)
		inner.Handle(widgetPath, widgetHandler)
	}
	if s.ApprovalSvc != nil {
		approvalPath, approvalHandler := approvalv1connect.NewApprovalServiceHandler(s.ApprovalSvc, s.handlerOptions()...)
		inner.Handle(approvalPath, approvalHandler)
	}
	if s.ThreadSvc != nil {
		threadPath, threadHandler := threadv1connect.NewThreadServiceHandler(s.ThreadSvc, s.handlerOptions()...)
		inner.Handle(threadPath, threadHandler)
	}
	if s.AdminSvc != nil {
		adminPath, adminHandler := adminv1connect.NewAdminServiceHandler(s.AdminSvc, s.handlerOptions()...)
		inner.Handle(adminPath, adminHandler)
	}
	if s.WebhookSvc != nil {
		hookPath, hookHandler := webhookv1connect.NewWebhookServiceHandler(s.WebhookSvc, s.handlerOptions()...)
		inner.Handle(hookPath, hookHandler)
	}
	if s.MemberSvc != nil {
		memberPath, memberHandler := memberv1connect.NewMemberServiceHandler(s.MemberSvc, s.handlerOptions()...)
		inner.Handle(memberPath, memberHandler)
	}
	if s.RoleSvc != nil {
		rolePath, roleHandler := rolev1connect.NewRoleServiceHandler(s.RoleSvc, s.handlerOptions()...)
		inner.Handle(rolePath, roleHandler)
	}
	if s.InviteSvc != nil {
		invitePath, inviteHandler := invitev1connect.NewInviteServiceHandler(s.InviteSvc, s.handlerOptions()...)
		inner.Handle(invitePath, inviteHandler)
	}

	if s.AuthSvc != nil {
		authPath, authHandler := authv1connect.NewAuthServiceHandler(s.AuthSvc, s.handlerOptions()...)
		inner.Handle(authPath, authHandler)
	}

	if s.OpenAPIEnabled {
		yamlBody, jsonBody := openAPI()
		if len(yamlBody) > 0 {
			guard := openAPIGuard(s.OpenAPIBasicAuth)
			inner.Handle("/openapi.yaml", s.recoverHTTP(guard(openAPIHandler(yamlBody, "application/yaml"))))
			inner.Handle("/openapi.json", s.recoverHTTP(guard(openAPIHandler(jsonBody, "application/json"))))
			inner.Handle("/docs", s.recoverHTTP(guard(docsHandler(basePath+"/api/openapi.yaml"))))
		}
	}

	mount := basePath + "/api"
	outer := http.NewServeMux()
	outer.Handle(mount+"/", http.StripPrefix(mount, inner))
	return outer
}

const rpcReadMaxBytes = 4 << 20

func (s *Server) handlerOptions() []connect.HandlerOption {
	ics := []connect.Interceptor{
		RequestID(),
	}
	if otel, err := OTel(nil, nil); err == nil && otel != nil {
		ics = append(ics, otel)
	}
	if s.deadline > 0 {
		ics = append(ics, requestDeadline(s.deadline, s.deadlineExempt))
	}
	ics = append(ics, Wrap(s.unexpected), authn.Interceptor(s.authn), tenantFromPrincipal(s.authn.Permissions), s.validator.interceptor())
	return []connect.HandlerOption{
		connect.WithRecover(s.recoverPanic),
		connect.WithInterceptors(ics...),
		connect.WithReadMaxBytes(rpcReadMaxBytes),
	}
}

func (s *Server) recoverPanic(ctx context.Context, _ connect.Spec, _ http.Header, p any) error {
	return Translate(ctx, fmt.Errorf("panic: %v", p), s.unexpected)
}

func (s *Server) recoverHTTP(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		defer func() {
			p := recover()
			if p == nil {
				return
			}
			err := fmt.Errorf("panic: %v", p)
			if s.unexpected != nil {
				_ = s.unexpected(r.Context(), "api: unexpected", err)
			}
			http.Error(w, "internal server error", http.StatusInternalServerError)
		}()
		next.ServeHTTP(w, r)
	})
}
