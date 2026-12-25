// @vitest-environment happy-dom
import type { McpServer } from '~/stores/mcpServers';
import { create } from '@bufbuild/protobuf';
import { timestampFromDate } from '@bufbuild/protobuf/wkt';
import { flushPromises } from '@vue/test-utils';
import { createPinia, setActivePinia } from 'pinia';
import { beforeEach, describe, expect, it, vi } from 'vitest';
import { WidgetConfigSchema, WidgetSchema, WidgetServerSchema } from '#gen/widget/v1/widget_pb';
import { mountPage } from '#test/mount-page';
import { connectError, setClient, setRoute } from '#test/nuxt-globals';
import WidgetPage from '~/pages/o/[org]/projects/[project]/agents/[agent]/channels/widget.vue';
import { useMcpServersStore } from '~/stores/mcpServers';

const agent = { id: 'agentagentagentagent3', slug: 'orders', name: 'Order assistant', projectId: 'prjprjprjprjprjprjprj' };

vi.mock('~/components/agent/useAgentPage', async () => {
  const { computed } = await import('vue');
  return { useAgentPage: async () => ({ agent: computed(() => agent), base: computed(() => '/o/acme/projects/shop/agents/orders') }) };
});

const palette = { accent: '#18181b', surface: '#ffffff', text: '#18181b' };
const widget = create(WidgetSchema, {
  id: 'wgtwgtwgtwgtwgtwgtwg2',
  agentId: agent.id,
  name: 'Help',
  allowSigned: true,
  allowedOrigins: ['https://a.example.com'],
  effectiveConfig: create(WidgetConfigSchema, { theme: { light: palette, dark: palette } }),
  updatedAt: timestampFromDate(new Date('2026-01-01T00:00:00Z')),
});

const client = { getWidget: vi.fn(), createWidget: vi.fn(), updateWidget: vi.fn(), getWidgetUsage: vi.fn(), endWidgetSessions: vi.fn(), deleteWidget: vi.fn() };

async function open(canSwitchOn = true) {
  client.getWidget.mockResolvedValue({ widget, server: create(WidgetServerSchema, { canSwitchOn }) });
  const w = await mountPage(WidgetPage);
  await flushPromises();
  return w;
}

const button = (w: Awaited<ReturnType<typeof open>>, text: string) => w.findAll('button').find(b => b.text() === text)!;

describe('the widget page', () => {
  beforeEach(() => {
    setActivePinia(createPinia());
    setRoute({ path: '/o/acme/projects/shop/agents/orders/channels/widget', params: { org: 'acme', project: 'shop', agent: 'orders' } });
    Object.values(client).forEach(fn => fn.mockReset());
    client.getWidgetUsage.mockResolvedValue({ runs: 0 });
    setClient('$widgetClient', client);
    setClient('$agentClient', { listAgentVersions: vi.fn().mockResolvedValue({ versions: [] }) });
  });

  it('offers to create a widget, and asks who can chat', async () => {
    client.getWidget.mockRejectedValue(connectError('WGT002'));
    const w = await mountPage(WidgetPage);
    await flushPromises();
    await button(w, 'widget.create').trigger('click');
    await w.get('form').trigger('submit');
    await flushPromises();
    expect(w.text()).toContain('widget.who_required');
    expect(client.createWidget).not.toHaveBeenCalled();
  });

  it('says why a server cannot switch a widget on, and keeps the switch off', async () => {
    const w = await open(false);
    expect(w.text()).toContain('widget.cannot_switch_on_why');
    expect(w.get('input.toggle').attributes('disabled')).toBeDefined();
  });

  it('offers a reload when the widget changed elsewhere', async () => {
    client.updateWidget.mockRejectedValue(connectError('WGT008'));
    const w = await open();
    await w.get('input.toggle').setValue(true);
    await button(w, 'common.save').trigger('click');
    await flushPromises();
    expect(w.text()).toContain('apperror.WGT008');
    await button(w, 'widget.reload').trigger('click');
    await flushPromises();
    expect(w.text()).not.toContain('apperror.WGT008');
    expect((w.get('input.toggle').element as HTMLInputElement).checked).toBe(false);
  });

  it('shows the look settings on their tab', async () => {
    const w = await open();
    await w.get('[role="radiogroup"] input[value="look"]').setValue(true);
    expect(w.text()).toContain('widget.colors_title');
  });
});

describe('the widget page: tools', () => {
  beforeEach(() => {
    setActivePinia(createPinia());
    setRoute({ path: '/o/acme/projects/shop/agents/orders/channels/widget', params: { org: 'acme', project: 'shop', agent: 'orders' } });
    client.getWidgetUsage.mockReset().mockResolvedValue({ runs: 0 });
    client.getWidget.mockReset().mockResolvedValue({ widget: create(WidgetSchema, { ...widget, allowAnonymous: true, dailyRunCap: 10 }) });
    setClient('$widgetClient', client);
    const tools = [{ name: 'find', requireApproval: false, visitors: true, freeWhen: [] }, { name: 'refund', requireApproval: true, freeWhen: [] }];
    setClient('$agentClient', { listAgentVersions: vi.fn().mockResolvedValue({ versions: [{ config: { maxCostCents: 3, mcpServers: [{ serverId: 'srv', tools, missing: false }], tools: [] } }] }) });
    useMcpServersStore().items = [{ id: 'srv', name: 'shop', auth: 'bearer', tools: [] } as unknown as McpServer];
  });

  it('lists what anonymous visitors get with the identity it acts as, and what signed people approve', async () => {
    const w = await mountPage(WidgetPage);
    await flushPromises();
    expect(w.text()).toContain('shop__find');
    expect(w.text()).toContain('widget.acts_as_key|{"server":"shop"}');
    expect(w.text()).toContain('widget.approval_body|{"tools":"shop__refund"}');
  });
});

describe('the widget page: unsaved edits', () => {
  beforeEach(() => {
    setActivePinia(createPinia());
    setRoute({ path: '/o/acme/projects/shop/agents/orders/channels/widget', params: { org: 'acme', project: 'shop', agent: 'orders' } });
    client.getWidgetUsage.mockReset().mockResolvedValue({ runs: 0 });
    client.getWidget.mockReset().mockResolvedValue({ widget });
    setClient('$widgetClient', client);
  });

  it('are not dropped by ending the chats: the button waits for a save', async () => {
    const w = await mountPage(WidgetPage);
    await flushPromises();
    const button = () => w.findAll('button').find(b => b.text() === 'widget.end_sessions')!;
    expect(button().attributes('disabled')).toBeUndefined();
    await w.get('header input[type="checkbox"]').setValue(true);
    expect(button().attributes('disabled')).toBeDefined();
    expect(w.text()).toContain('widget.end_sessions_save_first');
  });
});
