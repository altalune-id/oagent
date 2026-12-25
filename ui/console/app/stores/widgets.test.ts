import { create } from '@bufbuild/protobuf';
import { timestampFromDate } from '@bufbuild/protobuf/wkt';
import { createPinia, setActivePinia } from 'pinia';
import { beforeEach, describe, expect, it, vi } from 'vitest';
import { WidgetSchema, WidgetServerSchema } from '#gen/widget/v1/widget_pb';
import { connectError, setClient } from '#test/nuxt-globals';
import { useWidgetsStore } from './widgets';

const widget = create(WidgetSchema, { id: 'wgtwgtwgtwgtwgtwgtwg2', agentId: 'agentagentagentagent3', name: 'Help', updatedAt: timestampFromDate(new Date('2026-01-02T03:04:05Z')) });
const server = create(WidgetServerSchema, { canSwitchOn: true, baseUrl: 'https://agent.example.com', pageEmbed: true });
const client = {
  getWidget: vi.fn(),
  createWidget: vi.fn(),
  updateWidget: vi.fn(),
  deleteWidget: vi.fn(),
  endWidgetSessions: vi.fn(),
  getWidgetUsage: vi.fn(),
};

describe('widgets store', () => {
  beforeEach(() => {
    setActivePinia(createPinia());
    Object.values(client).forEach(fn => fn.mockReset());
    client.getWidget.mockResolvedValue({ widget, server, defaults: {} });
    client.getWidgetUsage.mockResolvedValue({ runs: 3, dailyRunCap: 10 });
    setClient('$widgetClient', client);
  });

  it('loads the agent\'s widget with what the server offers', async () => {
    const store = useWidgetsStore();
    await store.load('agentagentagentagent3');
    expect(client.getWidget).toHaveBeenCalledWith({ agentId: 'agentagentagentagent3' });
    expect(store.widget?.id).toBe(widget.id);
    expect(store.server?.canSwitchOn).toBe(true);
    expect(store.error).toBeNull();
  });

  it('takes a missing widget as not set up, not as a failure', async () => {
    client.getWidget.mockRejectedValue(connectError('WGT002'));
    const store = useWidgetsStore();
    await store.load('agentagentagentagent3');
    expect(store.widget).toBeNull();
    expect(store.error).toBeNull();
  });

  it('keeps another failure and shows no widget of another agent', async () => {
    const store = useWidgetsStore();
    await store.load('agentagentagentagent3');
    client.getWidget.mockRejectedValue(connectError('GEN900'));
    await store.load('agentagentagentagent4');
    expect(store.widget).toBeNull();
    expect(store.error).not.toBeNull();
  });

  it('saves against the time it read, and holds the answer', async () => {
    const saved = create(WidgetSchema, { ...widget, name: 'New' });
    client.updateWidget.mockResolvedValue({ widget: saved });
    const store = useWidgetsStore();
    await store.load('agentagentagentagent3');
    await store.save({ name: 'New' });
    expect(client.updateWidget).toHaveBeenCalledWith({ name: 'New', id: widget.id, expectedUpdatedAt: widget.updatedAt });
    expect(store.widget?.name).toBe('New');
  });

  it('keeps what it showed when a save is refused, and throws', async () => {
    client.updateWidget.mockRejectedValue(connectError('WGT008'));
    const store = useWidgetsStore();
    await store.load('agentagentagentagent3');
    await expect(store.save({ name: 'New' })).rejects.toThrow();
    expect(store.widget?.name).toBe('Help');
  });

  it('creates, ends sessions and removes', async () => {
    client.getWidget.mockRejectedValueOnce(connectError('WGT002'));
    client.createWidget.mockResolvedValue({ widget });
    client.endWidgetSessions.mockResolvedValue({ widget: create(WidgetSchema, { ...widget, name: 'Ended' }) });
    client.deleteWidget.mockResolvedValue({});
    const store = useWidgetsStore();
    await store.load('agentagentagentagent3');

    await store.create({ agentId: 'agentagentagentagent3', name: 'Help' });
    expect(store.widget?.id).toBe(widget.id);
    expect(client.getWidget).toHaveBeenCalledTimes(2);

    await store.endSessions();
    expect(client.endWidgetSessions).toHaveBeenCalledWith({ id: widget.id });
    expect(store.widget?.name).toBe('Ended');

    await store.remove();
    expect(client.deleteWidget).toHaveBeenCalledWith({ id: widget.id });
    expect(store.widget).toBeNull();
  });

  it('reads today\'s use, and leaves it unknown when that fails', async () => {
    const store = useWidgetsStore();
    await store.load('agentagentagentagent3');
    await store.loadUsage();
    expect(store.usage?.runs).toBe(3);
    client.getWidgetUsage.mockRejectedValue(connectError('GEN900'));
    await store.loadUsage();
    expect(store.usage).toBeNull();
    expect(store.usageError).not.toBeNull();
  });
});

describe('widgets store published version', () => {
  beforeEach(() => setActivePinia(createPinia()));

  it('reads the published version, an empty one when nothing is published', async () => {
    const listAgentVersions = vi.fn().mockResolvedValue({ versions: [{ config: { maxCostCents: 7, mcpServers: [], tools: [] } }] });
    setClient('$agentClient', { listAgentVersions });
    setClient('$widgetClient', client);
    const store = useWidgetsStore();
    await store.loadPublished('agentagentagentagent3');
    expect(listAgentVersions).toHaveBeenCalledWith({ agentId: 'agentagentagentagent3', limit: 1 });
    expect(store.costLimitCents).toBe(7);

    listAgentVersions.mockResolvedValue({ versions: [] });
    await store.loadPublished('agentagentagentagent3');
    expect(store.costLimitCents).toBe(0);

    listAgentVersions.mockRejectedValue(connectError('GEN900'));
    await store.loadPublished('agentagentagentagent3');
    expect(store.costLimitCents).toBeNull();
  });
});
