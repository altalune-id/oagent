import type { Integration } from '~/stores/integrations';
import type { McpServer } from '~/stores/mcpServers';
import { describe, expect, it } from 'vitest';
import { actsAs, visitorSwitch, visitorTools } from './visitorTools';

const server = (over: Partial<McpServer>) => ({ id: 's1', name: 'shop', auth: 'none', tools: [], ...over }) as McpServer;
const connected = { mcpServerId: 's1', status: 'connected', account: 'desk@example.com', connectedByName: 'Maya' } as Integration;

describe('actsAs', () => {
  it('names the connected account, the saved key, or none', () => {
    expect(actsAs(server({ auth: 'oauth' }), [connected])).toEqual({ key: 'widget.acts_as_account', params: { account: 'desk@example.com', member: 'Maya' } });
    expect(actsAs(server({ auth: 'oauth' }), [])).toEqual({ key: 'widget.acts_as_oauth', params: { server: 'shop' } });
    expect(actsAs(server({ auth: 'bearer' }), [])).toEqual({ key: 'widget.acts_as_key', params: { server: 'shop' } });
    expect(actsAs(server({ auth: 'header' }), [])).toEqual({ key: 'widget.acts_as_key', params: { server: 'shop' } });
    expect(actsAs(server({ auth: 'none' }), [])).toEqual({ key: 'widget.acts_as_nothing', params: { server: 'shop' } });
  });
});

describe('visitorSwitch', () => {
  const grant = { name: 'a', requireApproval: false };

  it('is offered for a read-only tool that needs no approval', () => {
    expect(visitorSwitch('read_only', grant)).toEqual({ shown: true, disabled: false });
  });

  it('is not offered for a tool that changes data, unless it is already on and can be turned off', () => {
    expect(visitorSwitch('changes', grant)).toEqual({ shown: false, disabled: false });
    expect(visitorSwitch('destructive', { ...grant, visitors: true })).toEqual({ shown: true, disabled: false });
    expect(visitorSwitch(undefined, { ...grant, visitors: true })).toEqual({ shown: true, disabled: false });
  });

  it('is shown but disabled for a tool that needs approval', () => {
    expect(visitorSwitch('read_only', { ...grant, requireApproval: true, visitors: true })).toEqual({ shown: true, disabled: true });
  });
});

describe('visitorTools', () => {
  const grants = [
    { serverId: 's1', missing: false, tools: [{ name: 'find', requireApproval: false, visitors: true }, { name: 'refund', requireApproval: true }] },
    { serverId: 'gone', missing: true, tools: [{ name: 'x', requireApproval: false, visitors: true }] },
  ];

  it('lists what anonymous visitors get and what asks a signed visitor to approve', () => {
    const got = visitorTools(grants, [server({ auth: 'bearer' })], []);
    expect(got.open).toEqual([{ name: 'shop__find', actsAs: { key: 'widget.acts_as_key', params: { server: 'shop' } } }]);
    expect(got.approval).toEqual(['shop__refund']);
  });
});
