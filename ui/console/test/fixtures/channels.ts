import type { MessageInitShape } from '@bufbuild/protobuf';
import type { Connection } from '#gen/channel/v1/channel_pb';
import { create } from '@bufbuild/protobuf';
import { timestampFromDate } from '@bufbuild/protobuf/wkt';
import { vi } from 'vitest';
import { ConnectionSchema, ConnectionStatus, CredentialKind, OpenwaDeviceSchema, OpenwaOrgSchema, OpenwaProjectSchema } from '#gen/channel/v1/channel_pb';
import { connectError, setClient } from '#test/nuxt-globals';

export const channelDefaults = {
  defaultOpenwaBaseUrl: 'https://openwa.altalune.id',
  replyFailure: 'Sorry, something went wrong on our side. Please try again in a moment.',
  replyVoice: 'Sorry, I couldn\'t understand that voice message. Please type your message instead.',
  replyPhotoUnreadable: 'I could not read that photo. Please describe it in text instead.',
  approvalPrompt: 'Need your OK first:\n{preview}\nReply YES or NO.',
  approvalExpired: 'That request expired, so nothing was done.',
  quietWindowMs: 3_000,
  quietMaxMs: 10_000,
  maxMessageAgeMinutes: 30,
  maxQuietMs: 15_000,
  tokenConnect: false,
};

export const orgIds = ['3f1c2a64-9b0e-4d57-8a21-6c5e7d90b1aa', '5a8b1c3d-2e4f-4a6b-9c7d-8e9f0a1b2c3d'] as const;
export const projectIds = ['7d2e9b10-44aa-4c3f-9e68-1b2c3d4e5f60', '9e4f2a61-55bb-4d40-8f79-2c3d4e5f6071'] as const;

export const openwaOrgs = [
  create(OpenwaOrgSchema, { id: orgIds[0], slug: 'altalune', name: 'Altalune', manager: true }),
  create(OpenwaOrgSchema, { id: orgIds[1], slug: 'tetangga', name: 'Tetangga', manager: false }),
];
export const openwaProjects = [
  create(OpenwaProjectSchema, { id: projectIds[0], slug: 'rumah', name: 'Rumah' }),
  create(OpenwaProjectSchema, { id: projectIds[1], slug: 'kantor', name: 'Kantor' }),
];
export const openwaDevices = [
  create(OpenwaDeviceSchema, { id: 'dev_8fK2pQ7mXr9Lt4Wv', name: 'Phone Budi', phone: '+628111', state: 'ready' }),
  create(OpenwaDeviceSchema, { id: 'dev_Zq3Lm8Wn2Xv7Kp4R', name: 'Phone Sari', phone: '+628222', state: 'ready' }),
];

export function connectionPB(over: MessageInitShape<typeof ConnectionSchema> = {}): Connection {
  return create(ConnectionSchema, {
    id: 'Ch8fK2pQ7mXr9Lt4WvN3c',
    orgId: 'B6rTn1YkM8wQz3XpL5vGd',
    projectId: 'x6MH9WPWjktMwCBKHy4pF',
    agentId: 'A7kPq2WxN4mLt8VcR3bZs',
    provider: 'openwa',
    enabled: true,
    status: ConnectionStatus.CONNECTED,
    baseUrl: 'https://openwa.altalune.id',
    openwaOrg: 'altalune',
    openwaProject: 'rumah',
    deviceId: 'dev_8fK2pQ7mXr9Lt4Wv',
    webhookUrl: 'https://oagent.altalune.id/hooks/openwa/Ch8fK2pQ7mXr9Lt4WvN3c',
    secretSet: true,
    quietWindowMs: 3_000,
    quietMaxMs: 10_000,
    replyFailure: channelDefaults.replyFailure,
    replyVoice: channelDefaults.replyVoice,
    replyPhotoUnreadable: channelDefaults.replyPhotoUnreadable,
    approvalPrompt: channelDefaults.approvalPrompt,
    approvalExpired: channelDefaults.approvalExpired,
    lastResultAt: timestampFromDate(new Date('2026-11-07T09:00:00Z')),
    ...over,
  });
}

// fakeChannelClient is an in-memory ChannelService: update takes only the changes but refuses an empty address field and a new URL or device without a key, like the server; create starts waiting without a secret and with a server webhook URL, setting a secret keeps the old one as secondary unless dropped, and secrets are never stored.
export function fakeChannelClient(seed: Connection[] = []) {
  const held = new Map(seed.map(c => [c.id, c]));
  let seq = 0;
  const found = (id: string) => {
    const c = held.get(id);
    if (!c) {
      throw connectError('CHN001');
    }
    return c;
  };
  const client = {
    listConnections: vi.fn(async ({ projectId, agentId }: { projectId: string, agentId?: string }) => ({ connections: [...held.values()].filter(c => c.projectId === projectId && (!agentId || c.agentId === agentId)) })),
    getChannelSettings: vi.fn(async () => ({ ...channelDefaults })),
    createTokenConnection: vi.fn(async (req: Record<string, unknown>) => {
      const id = `Ch${String(++seq).padStart(19, '0')}`;
      const c = connectionPB({
        id,
        projectId: req.projectId as string,
        agentId: req.agentId as string,
        status: ConnectionStatus.WAITING,
        credentialKind: CredentialKind.TOKEN,
        needsDevice: true,
        grantStatus: 'ok',
        baseUrl: req.baseUrl as string,
        openwaOrg: '',
        openwaProject: '',
        deviceId: '',
        webhookUrl: `https://oagent.altalune.id/hooks/openwa/${id}`,
        secretSet: false,
        lastResultAt: undefined,
      });
      held.set(id, c);
      return { connection: c };
    }),
    listOpenwaOrgs: vi.fn(async () => ({ orgs: openwaOrgs })),
    listOpenwaProjects: vi.fn(async () => ({ projects: openwaProjects })),
    listOpenwaDevices: vi.fn(async () => ({ devices: openwaDevices })),
    bindConnection: vi.fn(async (req: { id: string, openwaOrg: string, openwaProject: string, deviceId: string }) => {
      const c = create(ConnectionSchema, { ...found(req.id), openwaOrg: req.openwaOrg, openwaProject: req.openwaProject, deviceId: req.deviceId, needsDevice: false, secretSet: true });
      held.set(req.id, c);
      return { connection: c };
    }),
    getConnection: vi.fn(async ({ id }: { id: string }) => ({ connection: found(id) })),
    createConnection: vi.fn(async (req: Record<string, unknown>) => {
      const id = `Ch${String(++seq).padStart(19, '0')}`;
      const c = connectionPB({
        id,
        projectId: req.projectId as string,
        agentId: req.agentId as string,
        status: ConnectionStatus.WAITING,
        baseUrl: req.baseUrl as string,
        openwaOrg: req.openwaOrg as string,
        openwaProject: req.openwaProject as string,
        deviceId: req.deviceId as string,
        webhookUrl: `https://oagent.altalune.id/hooks/openwa/${id}`,
        secretSet: false,
        quietWindowMs: req.quietWindowMs as number,
        quietMaxMs: req.quietMaxMs as number,
        replyFailure: req.replyFailure as string,
        replyVoice: req.replyVoice as string,
        replyPhotoUnreadable: req.replyPhotoUnreadable as string,
        approvalPrompt: req.approvalPrompt as string,
        approvalExpired: req.approvalExpired as string,
        lastResultAt: undefined,
      });
      held.set(id, c);
      return { connection: c };
    }),
    updateConnection: vi.fn(async (req: Record<string, unknown> & { id: string }) => {
      const was = found(req.id);
      if (['baseUrl', 'openwaOrg', 'openwaProject', 'deviceId'].some(f => req[f] === '')) {
        throw connectError('GEN004');
      }
      if (((req.baseUrl && req.baseUrl !== was.baseUrl) || (req.deviceId && req.deviceId !== was.deviceId)) && !req.deviceKey) {
        throw connectError('CHN003');
      }
      const { id, deviceKey: _key, ...rest } = req;
      const c = create(ConnectionSchema, { ...found(id), ...rest });
      held.set(id, c);
      return { connection: c };
    }),
    setConnectionSecret: vi.fn(async ({ id, dropPrevious }: { id: string, signingSecret: string, dropPrevious: boolean }) => {
      const was = found(id);
      const c = create(ConnectionSchema, { ...was, secretSet: true, secondarySet: was.secretSet && !dropPrevious });
      held.set(id, c);
      return { connection: c };
    }),
    deleteConnection: vi.fn(async ({ id }: { id: string }) => {
      found(id);
      held.delete(id);
      return {};
    }),
  };
  setClient('$channelClient', client);
  return { client, held, set: (id: string, over: Partial<Connection>) => held.set(id, create(ConnectionSchema, { ...found(id), ...over })) };
}
