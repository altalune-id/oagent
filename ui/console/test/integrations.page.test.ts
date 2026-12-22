// @vitest-environment happy-dom
import { create } from '@bufbuild/protobuf';
import { flushPromises } from '@vue/test-utils';
import { createPinia, setActivePinia } from 'pinia';
import { beforeEach, describe, expect, it, vi } from 'vitest';
import { useToast } from '#base/components/ui/toast';
import { WhoamiResponseSchema } from '#gen/auth/v1/auth_pb';
import { IntegrationSchema, IntegrationStatus } from '#gen/integration/v1/integration_pb';
import { mountPage } from '#test/mount-page';
import { router, setClient, setKnownKeys, setRoute } from '#test/nuxt-globals';
import IntegrationsPage from '~/pages/o/[org]/projects/[project]/settings/integrations.vue';
import { useOrgsStore } from '~/stores/orgs';
import { useProjectsStore } from '~/stores/projects';

const orgId = 'V3StGXR8Z5jdHj6BmyT2a';
const projectId = 'x6MH9WPWjktMwCBKHy4pF';
const path = '/console/o/acme/projects/web/settings/integrations';
const free = create(IntegrationSchema, { catalogId: 'yasaku', name: 'Yasaku', description: 'Record expenses.', status: IntegrationStatus.NOT_CONNECTED });
const connected = create(IntegrationSchema, { catalogId: 'yasaku', name: 'yasaku', status: IntegrationStatus.CONNECTED, account: 'budi@example.com', issuerHost: 'othra.altalune.id', connectedByName: 'Budi' });

function seed(permissions: string[], integrations = [free], query: Record<string, string> = {}) {
  useOrgsStore().items = [{ id: orgId, slug: 'acme', name: 'Acme', role: 'owner', permissions: [] }];
  useProjectsStore().items = [{ id: projectId, orgId, slug: 'web', name: 'Web' }];
  const client = {
    listIntegrations: vi.fn().mockResolvedValue({ integrations }),
    disconnectIntegration: vi.fn().mockResolvedValue({ integration: free }),
  };
  setClient('$integrationClient', client);
  setClient('$authClient', { whoami: vi.fn().mockResolvedValue(create(WhoamiResponseSchema, { permissions })) });
  setRoute({ path: path.replace('/console', ''), params: { org: 'acme', project: 'web' }, query });
  return client;
}

beforeEach(() => {
  setActivePinia(createPinia());
  window.history.replaceState({}, '', path);
  useToast().toasts.splice(0);
});

describe('integrations page', () => {
  it('posts the connect form with the project and a return path under /console/', async () => {
    const client = seed(['mcpserver:read', 'mcpserver:write']);
    const w = await mountPage(IntegrationsPage);
    expect(client.listIntegrations).toHaveBeenCalledWith({ projectId });
    const form = w.find('form[method="post"]');
    expect(form.attributes('method')).toBe('post');
    expect(form.attributes('action')).toBe('/integrations/yasaku/connect');
    expect(form.find('input[name="project_id"]').element.value).toBe(projectId);
    expect(form.find('input[name="return_to"]').element.value).toBe(path);
    expect(form.find('input[name="return_to"]').element.value.startsWith('/console/')).toBe(true);
    expect(form.find('button[type="submit"]').text()).toBe('integrations.connect');
  });

  it('says what Connect does for a not-connected listing', async () => {
    seed(['mcpserver:write']);
    expect((await mountPage(IntegrationsPage)).text()).toContain('integrations.connect_hint');
  });

  it('omits the Connect hint in the read-only view', async () => {
    seed(['mcpserver:read']);
    expect((await mountPage(IntegrationsPage)).text()).not.toContain('integrations.connect_hint');
  });

  it('omits the Connect hint once connected', async () => {
    seed(['mcpserver:write'], [connected]);
    expect((await mountPage(IntegrationsPage)).text()).not.toContain('integrations.connect_hint');
  });

  it('shows the reconnect reason as a status alert and wraps the account', async () => {
    seed(['mcpserver:write'], [create(IntegrationSchema, { ...connected, status: IntegrationStatus.RECONNECT_NEEDED, reason: 'invalid_grant' })]);
    const w = await mountPage(IntegrationsPage);
    const reason = w.get('[role="status"]');
    expect(reason.text()).toContain('apperror.MCS010_invalid_grant');
    expect(reason.classes()).not.toContain('text-warning-content');
    expect(w.findAll('p').find(p => p.text().includes('integrations.connected_as'))!.classes()).toContain('wrap-anywhere');
  });

  it('toasts the outcome of a connect and drops it from the query', async () => {
    seed(['mcpserver:write'], [free], { connect: 'ok' });
    await mountPage(IntegrationsPage);
    expect(useToast().toasts.map(t => [t.kind, t.text])).toEqual([['success', 'integrations.connected']]);
    expect(router.replace).toHaveBeenCalledTimes(1);
    expect((router.replace.mock.calls[0]![0] as { query: Record<string, unknown> }).query.connect).toBeUndefined();
  });

  it('shows no Connect or Disconnect without mcpserver:write', async () => {
    seed(['mcpserver:read'], [connected]);
    const w = await mountPage(IntegrationsPage);
    expect(w.text()).toContain('yasaku');
    expect(w.find('form[method="post"]').exists()).toBe(false);
    expect(w.find('section').findAll('button')).toHaveLength(0);
  });

  it('asks before it disconnects, then calls the client', async () => {
    setKnownKeys();
    const client = seed(['mcpserver:write'], [connected]);
    const w = await mountPage(IntegrationsPage, { attachTo: document.body });
    await w.findAll('button').find(b => b.text() === 'integrations.disconnect')!.trigger('click');
    await flushPromises();
    expect(client.disconnectIntegration).not.toHaveBeenCalled();
    expect(w.text()).toContain('integrations.disconnect_confirm');
    const dialog = w.findAll('dialog').find(d => d.text().includes('integrations.disconnect_confirm'))!;
    await dialog.findAll('button').find(b => b.text() === 'integrations.disconnect')!.trigger('click');
    await flushPromises();
    expect(client.disconnectIntegration).toHaveBeenCalledWith({ projectId, catalogId: 'yasaku' });
    w.unmount();
  });
});
