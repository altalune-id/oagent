import { create } from '@bufbuild/protobuf';
import { timestampFromDate } from '@bufbuild/protobuf/wkt';
import { createPinia, setActivePinia } from 'pinia';
import { beforeEach, describe, expect, it, vi } from 'vitest';
import { IntegrationSchema, IntegrationStatus } from '#gen/integration/v1/integration_pb';
import { connectError, setClient, setKnownKeys } from '#test/nuxt-globals';
import { toIntegration, useIntegrationsStore } from './integrations';

const projectId = 'x6MH9WPWjktMwCBKHy4pF';
const at = new Date('2026-05-01T10:00:00Z');
const connectedPB = create(IntegrationSchema, {
  catalogId: 'yasaku',
  name: 'yasaku',
  description: 'Record expenses.',
  toolPrefix: 'yasaku',
  status: IntegrationStatus.CONNECTED,
  reason: '',
  mcpServerId: 'UxVy4UK3vmrHzPZ273hCA',
  account: 'budi@example.com',
  issuerHost: 'othra.altalune.id',
  connectedById: 'V3StGXR8Z5jdHj6BmyT2a',
  connectedByName: 'Budi',
  connectedAt: timestampFromDate(at),
});
const reconnectPB = create(IntegrationSchema, { catalogId: 'yasaku', name: 'yasaku', status: IntegrationStatus.RECONNECT_NEEDED, reason: 'invalid_grant' });
const freePB = create(IntegrationSchema, { catalogId: 'yasaku', name: 'yasaku', status: IntegrationStatus.NOT_CONNECTED });

describe('toIntegration', () => {
  it('maps every field and each status', () => {
    expect(toIntegration(connectedPB)).toEqual({
      catalogId: 'yasaku',
      name: 'yasaku',
      description: 'Record expenses.',
      toolPrefix: 'yasaku',
      status: 'connected',
      reason: '',
      mcpServerId: 'UxVy4UK3vmrHzPZ273hCA',
      account: 'budi@example.com',
      issuerHost: 'othra.altalune.id',
      connectedById: 'V3StGXR8Z5jdHj6BmyT2a',
      connectedByName: 'Budi',
      connectedAt: at,
    });
    expect(toIntegration(reconnectPB)).toMatchObject({ status: 'reconnect_needed', reason: 'invalid_grant', connectedAt: null });
    expect(toIntegration(freePB).status).toBe('not_connected');
  });
});

describe('useIntegrationsStore', () => {
  beforeEach(() => {
    setActivePinia(createPinia());
  });

  it('loads the catalog of a project', async () => {
    const listIntegrations = vi.fn().mockResolvedValue({ integrations: [connectedPB] });
    setClient('$integrationClient', { listIntegrations });
    const store = useIntegrationsStore();
    await store.load(projectId);
    expect(listIntegrations).toHaveBeenCalledWith({ projectId });
    expect(store.items).toEqual([toIntegration(connectedPB)]);
    expect(store.loaded).toBe(true);
    expect(store.loading).toBe(false);
    expect(store.error).toBeNull();
  });

  it('replaces the item with the disconnect response', async () => {
    const disconnectIntegration = vi.fn().mockResolvedValue({ integration: freePB });
    setClient('$integrationClient', { listIntegrations: vi.fn().mockResolvedValue({ integrations: [connectedPB] }), disconnectIntegration });
    const store = useIntegrationsStore();
    await store.load(projectId);
    await store.disconnect(projectId, 'yasaku');
    expect(disconnectIntegration).toHaveBeenCalledWith({ projectId, catalogId: 'yasaku' });
    expect(store.items).toEqual([toIntegration(freePB)]);
  });

  it('shows a load failure through the error message', async () => {
    setKnownKeys('apperror.X1');
    setClient('$integrationClient', { listIntegrations: vi.fn().mockRejectedValue(connectError('X1')) });
    const store = useIntegrationsStore();
    await store.load(projectId);
    expect(store.error?.message).toBe('apperror.X1');
    expect(store.loaded).toBe(false);
    expect(store.loading).toBe(false);
  });
});
