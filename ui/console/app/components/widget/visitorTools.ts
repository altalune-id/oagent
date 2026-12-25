import type { AgentGrant, AgentToolConfig } from '~/components/agent/configure/agentConfig';
import type { Integration } from '~/stores/integrations';
import type { McpServer, ToolHint } from '~/stores/mcpServers';
import { toolName } from '~/components/mcpserver/tools';

export interface ActsAs {
  key: string;
  params: Record<string, string>;
}

// actsAs names the identity every call to the server's tools is made with, whoever asked.
export function actsAs(server: McpServer, integrations: Integration[]): ActsAs {
  const account = integrations.find(i => i.mcpServerId === server.id && i.account);
  if (account) {
    return { key: 'widget.acts_as_account', params: { account: account.account, member: account.connectedByName } };
  }
  const keys = { oauth: 'widget.acts_as_oauth', bearer: 'widget.acts_as_key', header: 'widget.acts_as_key', none: 'widget.acts_as_nothing' };
  return { key: keys[server.auth], params: { server: server.name } };
}

// visitorSwitch says whether a granted tool offers "anonymous visitors can use it": read-only tools, plus any already on.
export function visitorSwitch(hint: ToolHint | undefined, grant: AgentToolConfig): { shown: boolean, disabled: boolean } {
  return { shown: hint === 'read_only' || !!grant.visitors, disabled: grant.requireApproval };
}

export function visitorTools(grants: AgentGrant[], servers: McpServer[], integrations: Integration[]) {
  const granted = grants.filter(g => !g.missing).flatMap((g) => {
    const server = servers.find(s => s.id === g.serverId);
    return server ? g.tools.map(tool => ({ server, tool, name: toolName(server.name, tool.name) })) : [];
  });
  return {
    open: granted.filter(t => t.tool.visitors && !t.tool.requireApproval).map(t => ({ name: t.name, actsAs: actsAs(t.server, integrations) })),
    approval: granted.filter(t => t.tool.requireApproval).map(t => t.name),
  };
}
