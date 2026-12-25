// Package permission holds the one table of the permissions each Connect procedure needs, for /api and MCP alike.
package permission

import (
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
	"altalune.id/oagent/internal/kernel/authz"
	"altalune.id/oagent/scope"
)

// Table maps every procedure to the permissions its caller must hold, all of them. SECURITY: a missing or empty entry is denied.
func Table() map[string][]string {
	return map[string][]string{
		orgv1connect.OrgServiceCreateOrgProcedure:       {scope.OrgWrite},
		orgv1connect.OrgServiceGetOrgProcedure:          {scope.OrgRead},
		orgv1connect.OrgServiceListOrgsProcedure:        {scope.OrgRead},
		orgv1connect.OrgServiceUpdateOrgProcedure:       {scope.OrgWrite},
		orgv1connect.OrgServiceListOrgActivityProcedure: {scope.MemberWrite},

		projectv1connect.ProjectServiceCreateProjectProcedure:            {scope.ProjectWrite},
		projectv1connect.ProjectServiceGetProjectProcedure:               {scope.ProjectRead},
		projectv1connect.ProjectServiceListProjectsProcedure:             {scope.ProjectRead},
		projectv1connect.ProjectServiceUpdateProjectProcedure:            {scope.ProjectWrite},
		projectv1connect.ProjectServiceUpdateProjectEnvironmentProcedure: {scope.ProjectWrite},

		agentv1connect.AgentServiceCreateAgentProcedure:       {scope.AgentWrite},
		agentv1connect.AgentServiceGetAgentProcedure:          {scope.AgentRead},
		agentv1connect.AgentServiceListAgentsProcedure:        {scope.AgentRead},
		agentv1connect.AgentServiceUpdateAgentProcedure:       {scope.AgentWrite},
		agentv1connect.AgentServiceDeleteAgentProcedure:       {scope.AgentWrite},
		agentv1connect.AgentServiceUpdateAgentDraftProcedure:  {scope.AgentWrite},
		agentv1connect.AgentServicePublishAgentProcedure:      {scope.AgentWrite, authz.NoToken},
		agentv1connect.AgentServiceListAgentVersionsProcedure: {scope.AgentRead},

		modelproviderv1connect.ModelProviderServiceCreateModelProviderProcedure: {scope.ProviderWrite},
		modelproviderv1connect.ModelProviderServiceGetModelProviderProcedure:    {scope.ProviderRead},
		modelproviderv1connect.ModelProviderServiceListModelProvidersProcedure:  {scope.ProviderRead},
		modelproviderv1connect.ModelProviderServiceUpdateModelProviderProcedure: {scope.ProviderWrite},
		modelproviderv1connect.ModelProviderServiceDeleteModelProviderProcedure: {scope.ProviderWrite},
		webtoolv1connect.WebToolServiceGetWebSearchProviderProcedure:            {scope.ProviderRead},
		webtoolv1connect.WebToolServiceSetWebSearchProviderProcedure:            {scope.ProviderWrite},
		webtoolv1connect.WebToolServiceDeleteWebSearchProviderProcedure:         {scope.ProviderWrite},
		webtoolv1connect.WebToolServiceListHTTPSecretsProcedure:                 {scope.ProviderRead},
		webtoolv1connect.WebToolServiceSetHTTPSecretProcedure:                   {scope.ProviderWrite},
		webtoolv1connect.WebToolServiceDeleteHTTPSecretProcedure:                {scope.ProviderWrite},

		knowledgev1connect.KnowledgeServiceCreateURLSourceProcedure:         {scope.KnowledgeWrite},
		knowledgev1connect.KnowledgeServiceCreateUploadSourceProcedure:      {scope.KnowledgeWrite},
		knowledgev1connect.KnowledgeServiceListKnowledgeSourcesProcedure:    {scope.KnowledgeRead},
		knowledgev1connect.KnowledgeServiceGetKnowledgeSourceProcedure:      {scope.KnowledgeRead},
		knowledgev1connect.KnowledgeServiceRefreshKnowledgeSourceProcedure:  {scope.KnowledgeWrite},
		knowledgev1connect.KnowledgeServiceDeleteKnowledgeSourceProcedure:   {scope.KnowledgeWrite},
		knowledgev1connect.KnowledgeServiceBeginUploadProcedure:             {scope.KnowledgeWrite},
		knowledgev1connect.KnowledgeServiceCompleteUploadProcedure:          {scope.KnowledgeWrite},
		knowledgev1connect.KnowledgeServiceListKnowledgeDocumentsProcedure:  {scope.KnowledgeRead},
		knowledgev1connect.KnowledgeServiceGetKnowledgeDocumentProcedure:    {scope.KnowledgeRead},
		knowledgev1connect.KnowledgeServiceDeleteKnowledgeDocumentProcedure: {scope.KnowledgeWrite},
		knowledgev1connect.KnowledgeServiceSetEmbeddingModelProcedure:       {scope.KnowledgeWrite},
		knowledgev1connect.KnowledgeServiceTestSearchProcedure:              {scope.KnowledgeRead},
		widgetv1connect.WidgetServiceGetWidgetProcedure:                     {scope.WidgetRead},
		widgetv1connect.WidgetServiceCreateWidgetProcedure:                  {scope.WidgetWrite},
		widgetv1connect.WidgetServiceUpdateWidgetProcedure:                  {scope.WidgetWrite},
		widgetv1connect.WidgetServiceDeleteWidgetProcedure:                  {scope.WidgetWrite},
		widgetv1connect.WidgetServiceEndWidgetSessionsProcedure:             {scope.WidgetWrite},
		widgetv1connect.WidgetServiceGetWidgetUsageProcedure:                {scope.WidgetRead},
		// SECURITY: a preview runs the agent, so it takes the right to run it.
		widgetv1connect.WidgetServiceCreatePreviewSessionProcedure:            {scope.RunCreate},
		memoryv1connect.MemoryServiceListMemoriesProcedure:                    {scope.MemoryRead},
		memoryv1connect.MemoryServiceDeleteMemoryProcedure:                    {scope.MemoryWrite},
		memoryv1connect.MemoryServiceClearMemoriesProcedure:                   {scope.MemoryWrite},
		memoryv1connect.MemoryServiceCreateMemoryStoreProcedure:               {scope.MemoryWrite},
		memoryv1connect.MemoryServiceListMemoryStoresProcedure:                {scope.MemoryRead},
		memoryv1connect.MemoryServiceGetMemoryStoreProcedure:                  {scope.MemoryRead},
		memoryv1connect.MemoryServiceDeleteMemoryStoreProcedure:               {scope.MemoryWrite},
		mcpserverv1connect.McpServerServiceCreateMcpServerProcedure:           {scope.McpserverWrite},
		mcpserverv1connect.McpServerServiceGetMcpServerProcedure:              {scope.McpserverRead},
		mcpserverv1connect.McpServerServiceListMcpServersProcedure:            {scope.McpserverRead},
		mcpserverv1connect.McpServerServiceUpdateMcpServerProcedure:           {scope.McpserverWrite},
		mcpserverv1connect.McpServerServiceDeleteMcpServerProcedure:           {scope.McpserverWrite},
		mcpserverv1connect.McpServerServiceListMcpServerToolsProcedure:        {scope.McpserverRead},
		integrationv1connect.IntegrationServiceListIntegrationsProcedure:      {scope.McpserverRead},
		integrationv1connect.IntegrationServiceDisconnectIntegrationProcedure: {scope.McpserverWrite},
		channelv1connect.ChannelServiceCreateConnectionProcedure:              {scope.ChannelWrite},
		channelv1connect.ChannelServiceGetConnectionProcedure:                 {scope.ChannelRead},
		channelv1connect.ChannelServiceListConnectionsProcedure:               {scope.ChannelRead},
		channelv1connect.ChannelServiceUpdateConnectionProcedure:              {scope.ChannelWrite},
		channelv1connect.ChannelServiceSetConnectionSecretProcedure:           {scope.ChannelWrite},
		channelv1connect.ChannelServiceDeleteConnectionProcedure:              {scope.ChannelWrite},
		channelv1connect.ChannelServiceGetChannelSettingsProcedure:            {scope.ChannelRead},
		channelv1connect.ChannelServiceCreateTokenConnectionProcedure:         {scope.ChannelWrite},
		channelv1connect.ChannelServiceListOpenwaOrgsProcedure:                {scope.ChannelWrite},
		channelv1connect.ChannelServiceListOpenwaProjectsProcedure:            {scope.ChannelWrite},
		channelv1connect.ChannelServiceListOpenwaDevicesProcedure:             {scope.ChannelWrite},
		channelv1connect.ChannelServiceBindConnectionProcedure:                {scope.ChannelWrite},
		enduserv1connect.EndUserServiceListEndUsersProcedure:                  {scope.ThreadRead},
		enduserv1connect.EndUserServiceGetEndUserProcedure:                    {scope.ThreadRead},
		enduserv1connect.EndUserServiceDeleteEndUserProcedure:                 {scope.EnduserWrite},
		approvalv1connect.ApprovalServiceListApprovalsProcedure:               {scope.ThreadRead},
		approvalv1connect.ApprovalServiceGetApprovalProcedure:                 {scope.ThreadRead},
		approvalv1connect.ApprovalServiceDecideApprovalProcedure:              {scope.ApprovalDecide},
		threadv1connect.ThreadServiceListThreadsProcedure:                     {scope.ThreadRead},
		threadv1connect.ThreadServiceGetThreadProcedure:                       {scope.ThreadRead},
		threadv1connect.ThreadServiceListThreadMessagesProcedure:              {scope.ThreadRead},
		threadv1connect.ThreadServiceListRunsProcedure:                        {scope.RunRead},
		threadv1connect.ThreadServiceGetRunProcedure:                          {scope.RunRead},
		threadv1connect.ThreadServiceCancelRunProcedure:                       {scope.RunCreate},

		apikeyv1connect.APIKeyServiceListAPIKeysProcedure:  {scope.ApikeyRead},
		apikeyv1connect.APIKeyServiceCreateAPIKeyProcedure: {authz.AnyAuthenticated, authz.NoToken},
		apikeyv1connect.APIKeyServiceRevokeAPIKeyProcedure: {authz.AnyAuthenticated, authz.NoToken},

		webhookv1connect.WebhookServiceGetWebhookProcedure:                   {scope.WebhookRead},
		webhookv1connect.WebhookServiceListWebhooksProcedure:                 {scope.WebhookRead},
		webhookv1connect.WebhookServiceListWebhookDeliveriesProcedure:        {scope.WebhookRead},
		webhookv1connect.WebhookServiceListWebhookDeliveryAttemptsProcedure:  {scope.WebhookRead},
		webhookv1connect.WebhookServiceCreateWebhookProcedure:                {scope.WebhookWrite},
		webhookv1connect.WebhookServiceUpdateWebhookProcedure:                {scope.WebhookWrite},
		webhookv1connect.WebhookServiceDeleteWebhookProcedure:                {scope.WebhookWrite},
		webhookv1connect.WebhookServiceRotateWebhookSecretProcedure:          {scope.WebhookWrite},
		webhookv1connect.WebhookServicePingWebhookProcedure:                  {scope.WebhookWrite},
		webhookv1connect.WebhookServiceRetryWebhookDeliveryProcedure:         {scope.WebhookWrite},
		webhookv1connect.WebhookServiceRetryFailedWebhookDeliveriesProcedure: {scope.WebhookWrite},

		memberv1connect.MemberServiceListMembersProcedure:   {scope.MemberRead},
		memberv1connect.MemberServiceSetMemberRoleProcedure: {scope.MemberWrite},
		memberv1connect.MemberServiceRemoveMemberProcedure:  {scope.MemberWrite},
		memberv1connect.MemberServiceLeaveOrgProcedure:      {authz.PersonOnly, authz.NoToken},
		rolev1connect.RoleServiceListRolesProcedure:         {scope.MemberRead},
		rolev1connect.RoleServiceCreateRoleProcedure:        {scope.RoleWrite},
		rolev1connect.RoleServiceUpdateRoleProcedure:        {scope.RoleWrite},
		rolev1connect.RoleServiceDeleteRoleProcedure:        {scope.RoleWrite},

		invitev1connect.InviteServiceListInvitesProcedure:        {scope.MemberRead},
		invitev1connect.InviteServiceCreateInviteProcedure:       {scope.MemberWrite, authz.NoToken},
		invitev1connect.InviteServiceResendInviteProcedure:       {scope.MemberWrite, authz.NoToken},
		invitev1connect.InviteServiceRevokeInviteProcedure:       {scope.MemberWrite},
		invitev1connect.InviteServiceDraftInviteProcedure:        {scope.MemberWrite},
		invitev1connect.InviteServiceConfirmDraftInviteProcedure: {scope.MemberWrite, authz.NoToken},
		invitev1connect.InviteServiceDiscardDraftInviteProcedure: {scope.MemberWrite},

		authv1connect.AuthServiceWhoamiProcedure:            {authz.AnyAuthenticated},
		authv1connect.AuthServiceUpdateProfileProcedure:     {authz.PersonOnly, authz.NoToken},
		authv1connect.AuthServiceChangePasswordProcedure:    {authz.PersonOnly, authz.NoToken},
		authv1connect.AuthServiceSignOutEverywhereProcedure: {authz.PersonOnly, authz.NoToken},
		authv1connect.AuthServiceSetActiveOrgProcedure:      {authz.PersonOnly, authz.NoToken},
		authv1connect.AuthServiceCreateOwnOrgProcedure:      {authz.PersonOnly, authz.NoToken},
		authv1connect.AuthServiceListMyInvitesProcedure:     {authz.PersonOnly, authz.NoToken},
		authv1connect.AuthServiceAcceptMyInviteProcedure:    {authz.PersonOnly, authz.NoToken},

		adminv1connect.AdminServiceStartSupportProcedure:         {authz.StaffOnly},
		adminv1connect.AdminServiceRenewSupportProcedure:         {authz.StaffOnly},
		adminv1connect.AdminServiceExitSupportProcedure:          {authz.StaffOnly},
		adminv1connect.AdminServiceListOrgsProcedure:             {authz.StaffOnly},
		adminv1connect.AdminServiceGetOrgProcedure:               {authz.StaffOnly},
		adminv1connect.AdminServiceListUsersProcedure:            {authz.StaffOnly},
		adminv1connect.AdminServiceSuspendUserProcedure:          {authz.StaffOnly},
		adminv1connect.AdminServiceUnsuspendUserProcedure:        {authz.StaffOnly},
		adminv1connect.AdminServiceListLimitsProcedure:           {authz.StaffOnly},
		adminv1connect.AdminServiceSetLimitProcedure:             {authz.StaffOnly},
		adminv1connect.AdminServiceClearLimitProcedure:           {authz.StaffOnly},
		adminv1connect.AdminServiceListPlatformActivityProcedure: {authz.StaffOnly},
	}
}

// For returns the permissions procedure needs, or nil for an unknown procedure (which is denied).
func For(procedure string) []string { return Table()[procedure] }
