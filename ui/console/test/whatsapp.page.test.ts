// @vitest-environment happy-dom
import { create } from '@bufbuild/protobuf';
import { flushPromises } from '@vue/test-utils';
import { createPinia, setActivePinia } from 'pinia';
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest';
import { channelDefaults, connectionPB, fakeChannelClient, projectIds as openwaProjectIds, orgIds } from '~~/test/fixtures/channels';
import { fakeRuntimeClients } from '~~/test/fixtures/runtime';
import { useToast } from '#base/components/ui/toast';
import { WhoamiResponseSchema } from '#gen/auth/v1/auth_pb';
import { ConnectionStatus, CredentialKind } from '#gen/channel/v1/channel_pb';
import { mountPage } from '#test/mount-page';
import { connectError, router, setClient, setKnownKeys, setRoute } from '#test/nuxt-globals';
import ChannelsPage from '~/pages/o/[org]/projects/[project]/agents/[agent]/channels/whatsapp.vue';
import { useOrgsStore } from '~/stores/orgs';
import { useProjectsStore } from '~/stores/projects';

const orgId = 'B6rTn1YkM8wQz3XpL5vGd';
const projectId = 'x6MH9WPWjktMwCBKHy4pF';
const agent = { id: 'A7kPq2WxN4mLt8VcR3bZs', projectId, slug: 'yasaku-keuangan', name: 'Yasaku Keuangan', description: '', publishedVersion: 4 };
const draft = { instructions: 'Halo', providerId: 'Pv6tQm2ZxR8wKp3VbNc4K', model: 'openai/gpt-4.1-mini', helperModel: '', temperature: 0.3, maxSteps: 12, maxCostCents: 20, mcpServers: [], providerMissing: false, tools: [] };
const writer = ['agent:read', 'channel:read', 'channel:write'];
const path = '/console/o/acme/projects/rumah/agents/yasaku-keuangan/channels/whatsapp';
const signedIn = (over = {}) => connectionPB({ credentialKind: CredentialKind.TOKEN, grantStatus: 'ok', connectedAs: 'budi@example.com', connectedById: 'U1', status: ConnectionStatus.CONNECTED, ...over });
const needsDevice = () => signedIn({ needsDevice: true, status: ConnectionStatus.WAITING, openwaOrg: '', openwaProject: '', deviceId: '', secretSet: false });

async function page(connections: ReturnType<typeof connectionPB>[] = [], permissions = writer, query: Record<string, string> = {}, tokenConnect = false) {
  useOrgsStore().items = [{ id: orgId, slug: 'acme', name: 'Acme', role: 'owner', permissions: [] }];
  useProjectsStore().items = [{ id: projectId, orgId, slug: 'rumah', name: 'Rumah Tangga' }];
  setRoute({ path: path.replace('/console', ''), params: { org: 'acme', project: 'rumah', agent: agent.slug }, query });
  setClient('$authClient', { whoami: vi.fn().mockResolvedValue(create(WhoamiResponseSchema, { name: 'Budi', permissions })) });
  setClient('$agentClient', {
    listAgents: vi.fn().mockResolvedValue({ agents: [agent] }),
    getAgent: vi.fn().mockResolvedValue({ agent: { ...agent, draft, unpublishedChanges: false } }),
    listAgentVersions: vi.fn().mockResolvedValue({ versions: [] }),
  });
  setClient('$memberClient', { listMembers: vi.fn().mockResolvedValue({ members: [{ userId: 'U1', name: 'Budi', email: 'budi@example.com' }] }) });
  const fake = fakeChannelClient(connections);
  fake.client.getChannelSettings.mockResolvedValue({ ...channelDefaults, tokenConnect });
  const w = await mountPage(ChannelsPage, { attachTo: document.body });
  await flushPromises();
  return { w, ...fake };
}

const open = (w: Awaited<ReturnType<typeof page>>['w']) => w.findAll('dialog').find(d => (d.element as HTMLDialogElement).open);

beforeEach(() => {
  localStorage.clear();
  setActivePinia(createPinia());
  fakeRuntimeClients();
  window.history.replaceState({}, '', path);
  useToast().toasts.splice(0);
  vi.stubGlobal('definePageMeta', vi.fn());
});

afterEach(() => {
  vi.unstubAllGlobals();
});

describe('whatsapp page, sign in to GOpenWA', () => {
  it('toasts the connect outcome, drops it from the query, and maps forbidden to the channel text', async () => {
    await page([signedIn()], writer, { connect: 'ok' });
    expect(useToast().toasts.map(t => [t.kind, t.text])).toEqual([['success', 'integrations.connected']]);
    expect((router.replace.mock.calls.at(-1)![0] as { query: Record<string, unknown> }).query.connect).toBeUndefined();
    useToast().toasts.splice(0);
    await page([signedIn()], writer, { connect: 'forbidden' });
    expect(useToast().toasts.map(t => [t.kind, t.text])).toEqual([['error', 'openwa.connect_forbidden']]);
  });

  it('opens the device picker when a signed-in connection has no device, and binds', async () => {
    const { w, client } = await page([needsDevice()], writer, { connect: 'ok' });
    const dialog = open(w)!;
    expect(dialog.text()).toContain('openwa.pick_title');
    expect(client.listOpenwaOrgs).toHaveBeenCalledOnce();
    const selects = dialog.findAll('select');
    await selects[0]!.setValue(orgIds[0]);
    await flushPromises();
    await dialog.findAll('select')[1]!.setValue(openwaProjectIds[0]);
    await flushPromises();
    await dialog.findAll('select')[2]!.setValue('dev_8fK2pQ7mXr9Lt4Wv');
    await dialog.findAll('button').find(b => b.text() === 'openwa.bind')!.trigger('click');
    await flushPromises();
    expect(client.bindConnection).toHaveBeenCalledWith({ id: expect.any(String), openwaOrg: orgIds[0], openwaProject: openwaProjectIds[0], deviceId: 'dev_8fK2pQ7mXr9Lt4Wv' });
    expect(open(w)).toBeUndefined();
  });

  it('opens the picker for an unbound connection, and the button reopens it after a cancel', async () => {
    const { w } = await page([needsDevice()]);
    expect(open(w)!.text()).toContain('openwa.pick_org');
    expect(w.text()).toContain('openwa.needs_device');
    await open(w)!.findAll('button').find(b => b.text() === 'common.cancel')!.trigger('click');
    expect(open(w)).toBeUndefined();
    await w.findAll('button').find(b => b.text() === 'openwa.pick_title')!.trigger('click');
    await flushPromises();
    expect(open(w)!.text()).toContain('openwa.pick_org');
  });

  it('names the signed-in account and member, wrapping long text', async () => {
    const { w } = await page([signedIn()]);
    const line = w.findAll('p').find(p => p.text().includes('openwa.connected_as'))!;
    expect(line.classes()).toContain('break-words');
  });

  it('asks for a new sign-in on reconnect_needed, with the reason and a form that posts the return path', async () => {
    setKnownKeys('apperror.CHN007_invalid_grant');
    const { w } = await page([signedIn({ grantStatus: 'reconnect_needed', grantReason: 'invalid_grant' })]);
    const reason = w.get('[role="status"]');
    expect(reason.text()).toContain('apperror.CHN007_invalid_grant');
    expect(reason.classes()).toContain('text-base-content');
    const form = w.get('form[method="post"]');
    expect(form.attributes('action')).toMatch(/^\/channels\/[\w-]+\/connect$/);
    expect(form.get('input[name="return_to"]').element.value).toBe(path);
    const submit = form.get('button[type="submit"]');
    expect(submit.text()).toBe('openwa.reconnect');
    expect(submit.attributes('aria-label')).toBeTruthy();
  });

  it('lets a token connection that never signed in sign in, with no picker and no signed-in text', async () => {
    const { w, client } = await page([signedIn({ needsDevice: true, grantStatus: '', connectedAs: '', connectedById: '', status: ConnectionStatus.WAITING, openwaOrg: '', openwaProject: '', deviceId: '', secretSet: false })], writer, { connect: 'ok' });
    expect(open(w)).toBeUndefined();
    expect(client.listOpenwaOrgs).not.toHaveBeenCalled();
    expect(w.text()).not.toContain('openwa.needs_device');
    expect(w.text()).toContain('openwa.signin_needed');
    const form = w.get('form[method="post"]');
    expect(form.attributes('action')).toMatch(/^\/channels\/[\w-]+\/connect$/);
    expect(form.get('button[type="submit"]').text()).toBe('openwa.sign_in');
  });

  it('reads KeyRefused on a token row as a refused sign-in', async () => {
    const { w } = await page([signedIn({ status: ConnectionStatus.KEY_REFUSED })]);
    expect(w.text()).toContain('openwa.status_token_refused');
  });

  it('hides sign-in and device actions from a read-only member', async () => {
    const { w } = await page([needsDevice()], ['agent:read', 'channel:read']);
    expect(open(w)).toBeUndefined();
    expect(w.findAll('button').some(b => b.text() === 'openwa.pick_title')).toBe(false);
    expect(w.find('form[method="post"]').exists()).toBe(false);
  });

  it('starts the sign-in from the connect modal with a form that posts the return path', async () => {
    const { w, client } = await page([], writer, {}, true);
    await w.findAll('button').find(b => b.text().includes('openwa.connect'))!.trigger('click');
    const dialog = open(w)!;
    expect(dialog.text()).toContain('openwa.method_title');
    await dialog.findAll('button').find(b => b.text() === 'openwa.next')!.trigger('click');
    await dialog.get('input[type="url"]').setValue('https://openwa.altalune.id');
    await open(w)!.findAll('button').find(b => b.text() === 'openwa.save')!.trigger('click');
    await flushPromises();
    expect(client.createTokenConnection).toHaveBeenCalledOnce();
    const form = open(w)!.get('form[method="post"]');
    expect(form.attributes('action')).toMatch(/^\/channels\/[\w-]+\/connect$/);
    expect(form.get('input[name="return_to"]').element.value).toBe(path);
    expect(form.get('button[type="submit"]').text()).toBe('openwa.sign_in');
  });

  it('shows CHN008 as an alert in the picker when the bind is refused', async () => {
    setKnownKeys('apperror.CHN008');
    const { w, client } = await page([needsDevice()], writer, { connect: 'ok' });
    client.bindConnection.mockRejectedValueOnce(connectError('CHN008'));
    const dialog = open(w)!;
    await dialog.findAll('select')[0]!.setValue(orgIds[0]);
    await flushPromises();
    await dialog.findAll('select')[1]!.setValue(openwaProjectIds[0]);
    await flushPromises();
    await dialog.findAll('select')[2]!.setValue('dev_8fK2pQ7mXr9Lt4Wv');
    await dialog.findAll('button').find(b => b.text() === 'openwa.bind')!.trigger('click');
    await flushPromises();
    expect(open(w)!.text()).toContain('apperror.CHN008');
  });
});
