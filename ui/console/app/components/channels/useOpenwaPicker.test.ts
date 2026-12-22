import { createPinia, setActivePinia } from 'pinia';
import { beforeEach, describe, expect, it } from 'vitest';
import { effectScope } from 'vue';
import { connectionPB, fakeChannelClient, orgIds, projectIds } from '~~/test/fixtures/channels';
import { CredentialKind } from '#gen/channel/v1/channel_pb';
import { connectError, setKnownKeys } from '#test/nuxt-globals';
import { useChannelsStore } from '~/stores/channels';
import { useOpenwaPicker } from './useOpenwaPicker';

const projectId = 'x6MH9WPWjktMwCBKHy4pF';
const agentId = 'A7kPq2WxN4mLt8VcR3bZs';
const token = (over = {}) => connectionPB({ credentialKind: CredentialKind.TOKEN, needsDevice: true, openwaOrg: '', openwaProject: '', deviceId: '', secretSet: false, ...over });

async function picker(seed = [token()]) {
  const fake = fakeChannelClient(seed);
  await useChannelsStore().load(projectId, agentId);
  const id = seed[0]!.id;
  const p = effectScope().run(() => useOpenwaPicker(() => id))!;
  return { ...fake, p, id };
}

beforeEach(() => {
  setActivePinia(createPinia());
});

describe('useOpenwaPicker', () => {
  it('loads orgs, then the projects of the chosen org, then the devices of the chosen project', async () => {
    const { client, p, id } = await picker();
    await p.load();
    expect(client.listOpenwaOrgs).toHaveBeenCalledWith({ id });
    expect(p.orgs.value.map(o => o.slug)).toEqual(['altalune', 'tetangga']);
    expect(client.listOpenwaProjects).not.toHaveBeenCalled();
    await p.pickOrg(orgIds[0]);
    expect(client.listOpenwaProjects).toHaveBeenCalledWith({ id, org: orgIds[0] });
    expect(p.projects.value.map(x => x.slug)).toEqual(['rumah', 'kantor']);
    expect(client.listOpenwaDevices).not.toHaveBeenCalled();
    await p.pickProject(projectIds[0]);
    expect(client.listOpenwaDevices).toHaveBeenCalledWith({ id, project: projectIds[0] });
    expect(p.devices.value).toHaveLength(2);
    expect(p.loading.value).toBe(false);
  });

  it('clears the lower choices when a higher one changes', async () => {
    const { p } = await picker();
    await p.load();
    await p.pickOrg(orgIds[0]);
    await p.pickProject(projectIds[0]);
    p.device.value = 'dev_8fK2pQ7mXr9Lt4Wv';
    await p.pickOrg(orgIds[1]);
    expect([p.project.value, p.device.value, p.devices.value]).toEqual(['', '', []]);
  });

  it('preselects the pins of a reconnect and loads the lists they need', async () => {
    const { client, p } = await picker([token({ needsDevice: false, openwaOrg: orgIds[0], openwaProject: projectIds[0], deviceId: 'dev_8fK2pQ7mXr9Lt4Wv' })]);
    await p.load();
    expect([p.org.value, p.project.value, p.device.value]).toEqual([orgIds[0], projectIds[0], 'dev_8fK2pQ7mXr9Lt4Wv']);
    expect(client.listOpenwaProjects).toHaveBeenCalledOnce();
    expect(client.listOpenwaDevices).toHaveBeenCalledOnce();
  });

  it('sends org and project ids, not slugs', async () => {
    const uuid = /^[\da-f]{8}-[\da-f]{4}-[\da-f]{4}-[\da-f]{4}-[\da-f]{12}$/;
    const { client, p } = await picker();
    await p.load();
    await p.pickOrg(p.orgs.value[0]!.id);
    await p.pickProject(p.projects.value[0]!.id);
    p.device.value = 'dev_8fK2pQ7mXr9Lt4Wv';
    await p.bind();
    const { org } = (client.listOpenwaProjects.mock.calls as unknown as [{ org: string }][])[0]![0];
    const { project } = (client.listOpenwaDevices.mock.calls as unknown as [{ project: string }][])[0]![0];
    const bound = (client.bindConnection.mock.calls as unknown as [{ openwaOrg: string, openwaProject: string }][])[0]![0];
    expect([org, project, bound.openwaOrg, bound.openwaProject].every(v => uuid.test(v))).toBe(true);
  });

  it('binds the choice through the store', async () => {
    const { client, p, id } = await picker();
    await p.load();
    await p.pickOrg(orgIds[0]);
    await p.pickProject(projectIds[0]);
    p.device.value = 'dev_8fK2pQ7mXr9Lt4Wv';
    expect(await p.bind()).toBe(true);
    expect(client.bindConnection).toHaveBeenCalledWith({ id, openwaOrg: orgIds[0], openwaProject: projectIds[0], deviceId: 'dev_8fK2pQ7mXr9Lt4Wv' });
    expect(useChannelsStore().connection(agentId)?.needsDevice).toBe(false);
  });

  it('does not bind an incomplete choice', async () => {
    const { client, p } = await picker();
    await p.load();
    expect(await p.bind()).toBe(false);
    expect(client.bindConnection).not.toHaveBeenCalled();
  });

  it('shows CHN010 when GOpenWA does not know the account, and CHN008 when the bind is refused', async () => {
    setKnownKeys('apperror.CHN010', 'apperror.CHN008');
    const { client, p } = await picker();
    client.listOpenwaOrgs.mockRejectedValueOnce(connectError('CHN010'));
    await p.load();
    expect(p.error.value?.message).toBe('apperror.CHN010');
    await p.load();
    await p.pickOrg(orgIds[0]);
    await p.pickProject(projectIds[0]);
    p.device.value = 'dev_8fK2pQ7mXr9Lt4Wv';
    client.bindConnection.mockRejectedValueOnce(connectError('CHN008'));
    expect(await p.bind()).toBe(false);
    expect(p.error.value?.message).toBe('apperror.CHN008');
    expect(p.binding.value).toBe(false);
  });
});
