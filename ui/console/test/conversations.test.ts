// @vitest-environment happy-dom
import { create } from '@bufbuild/protobuf';
import { flushPromises, RouterLinkStub } from '@vue/test-utils';
import { createPinia, setActivePinia } from 'pinia';
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest';

import { WhoamiResponseSchema } from '#gen/auth/v1/auth_pb';
import { RunSchema, RunStatus, ThreadMessageSchema, ThreadSchema } from '#gen/thread/v1/thread_pb';
import { mountPage } from '#test/mount-page';
import { route, router, setClient, setKnownKeys, setRoute } from '#test/nuxt-globals';
import ThreadPage from '~/pages/o/[org]/projects/[project]/agents/[agent]/threads/[thread].vue';
import ThreadsPage from '~/pages/o/[org]/projects/[project]/agents/[agent]/threads/index.vue';
import { useOrgsStore } from '~/stores/orgs';
import { useProjectsStore } from '~/stores/projects';
import { useThreadsStore } from '~/stores/threads';

const orgId = 'B6rTn1YkM8wQz3XpL5vGd';
const projectId = 'x6MH9WPWjktMwCBKHy4pF';
const yasaku = { id: 'Y4sKu8RmT2pLq6WnX9cVb', projectId, slug: 'yasaku-keuangan', name: 'Yasaku Keuangan', description: '', publishedVersion: 4 };
const other = { ...yasaku, id: 'Ot8KqRm2LxW4pTn6Vc9Bd', slug: 'tagihan', name: 'Tagihan' };

function seed(path: string, params: Record<string, string>, permissions = ['agent:read', 'agent:write'], query: Record<string, string> = {}) {
  useOrgsStore().items = [{ id: orgId, slug: 'acme', name: 'Acme', role: 'owner', permissions: [] }];
  useProjectsStore().items = [{ id: projectId, orgId, slug: 'rumah', name: 'Rumah Tangga' }];
  setRoute({ path: `/o/acme/projects/rumah${path}`, params: { org: 'acme', project: 'rumah', ...params }, query });
  setClient('$authClient', { whoami: vi.fn().mockResolvedValue(create(WhoamiResponseSchema, { permissions })) });
  setClient('$agentClient', { listAgents: vi.fn().mockResolvedValue({ agents: [yasaku, other] }) });
}

const button = (w: { findAll: (s: string) => { text: () => string }[] }, text: string) => w.findAll('button').find(b => b.text().includes(text)) as unknown as { trigger: (e: string) => Promise<void> };

beforeEach(() => {
  setActivePinia(createPinia());
  vi.stubGlobal('definePageMeta', vi.fn());
});

afterEach(() => {
  vi.useRealTimers();
});

describe('threads page', () => {
  it('loads more threads from the button while a next page exists', async () => {
    seed('/agents/tagihan/threads', { agent: 'tagihan' });
    const th = (id: string) => create(ThreadSchema, { id, projectId, agentId: other.id, kind: 'api', endUserLabel: id });
    const listThreads = vi.fn().mockResolvedValueOnce({ threads: [th('Th1aaaaaaaaaaaaaaaaaa')], nextPageToken: 'p2' }).mockResolvedValue({ threads: [th('Th2bbbbbbbbbbbbbbbbbb')], nextPageToken: '' });
    setClient('$threadClient', { listThreads });
    const w = await mountPage(ThreadsPage);
    await flushPromises();
    await button(w, 'approvals.load_more').trigger('click');
    await flushPromises();
    expect(listThreads).toHaveBeenLastCalledWith(expect.objectContaining({ pageToken: 'p2' }));
    expect(w.findAll('tbody tr')).toHaveLength(2);
    expect(w.findAll('button').some(b => b.text() === 'approvals.load_more')).toBe(false);
  });

  it('lists the sample conversations and filters by channel, status and words', async () => {
    seed('/agents/yasaku-keuangan/threads', { agent: 'yasaku-keuangan' });
    const w = await mountPage(ThreadsPage);
    expect(w.get('h1').text()).toBe('threads.title');
    expect(w.text()).toContain('threads.preview_note');
    expect(w.findAll('tbody tr')).toHaveLength(4);
    expect(w.get('tbody').text()).toContain('Sari: transfer 200rb ke BCA');
    expect(w.get('tbody').text()).toContain('threads.api_user|{"id":"cust_0001"}');
    const group = w.get('[role="group"]');
    expect(w.get(`#${group.attributes('aria-labelledby')}`).text()).toBe('threads.col_channel');
    const whatsapp = group.findAll('button')[0]!;
    await whatsapp.trigger('click');
    expect(whatsapp.attributes('aria-pressed')).toBe('true');
    expect(whatsapp.find('[data-icon="lucide:check"]').exists()).toBe(true);
    expect(w.findAll('tbody tr')).toHaveLength(2);
    await flushPromises();
    expect(router.replace).toHaveBeenLastCalledWith({ query: { channel: 'whatsapp' } });
    await w.get('input[type="search"]').setValue('zzz');
    expect(w.text()).toContain('threads.no_match');
    await button(w, 'threads.clear').trigger('click');
    expect(w.findAll('tbody tr')).toHaveLength(4);
    await w.get('select').setValue('cancelled');
    expect(w.findAll('tbody tr')).toHaveLength(1);
  });

  it('starts from the filter in the URL', async () => {
    seed('/agents/yasaku-keuangan/threads', { agent: 'yasaku-keuangan' }, ['agent:read'], { channel: 'api', q: 'makan' });
    const w = await mountPage(ThreadsPage);
    expect(w.findAll('tbody tr')).toHaveLength(1);
    expect((w.get('input[type="search"]').element as HTMLInputElement).value).toBe('makan');
    route.query = { channel: 'whatsapp' };
    await flushPromises();
    expect(w.findAll('tbody tr')).toHaveLength(2);
    expect((w.get('input[type="search"]').element as HTMLInputElement).value).toBe('');
  });

  it('starts empty for another agent with links to Try it and Channels', async () => {
    seed('/agents/tagihan/threads', { agent: 'tagihan' });
    const listThreads = vi.fn().mockResolvedValue({ threads: [], nextPageToken: '' });
    setClient('$threadClient', { listThreads });
    const w = await mountPage(ThreadsPage);
    expect(w.text()).toContain('threads.empty');
    expect(w.text()).not.toContain('threads.preview_note');
    expect(w.text()).not.toContain('preview.badge');
    expect(listThreads).toHaveBeenCalledWith(expect.objectContaining({ agentId: 'Ot8KqRm2LxW4pTn6Vc9Bd', pageToken: '' }));
  });
});

describe('thread view', () => {
  it('opens on the newest messages and loads earlier ones from the button', async () => {
    const threadId = 'Th3kP9wQ2mXr7LtV5nBcZ';
    const thread = create(ThreadSchema, { id: threadId, projectId, agentId: other.id, kind: 'api', endUserLabel: 'API user ·…a91f', runCount: 0n, lastSeq: 60n });
    const said = (from: number, n: number) => Array.from({ length: n }, (_, i) => create(ThreadMessageSchema, { seq: BigInt(from + i), role: 'user', message: { content: `m${from + i}` } }));
    const client = {
      listThreads: vi.fn().mockResolvedValue({ threads: [thread], nextPageToken: '' }),
      getThread: vi.fn().mockResolvedValue({ thread }),
      listRuns: vi.fn().mockResolvedValue({ runs: [], nextPageToken: '' }),
      listThreadMessages: vi.fn().mockResolvedValueOnce({ messages: said(11, 50) }).mockResolvedValue({ messages: said(1, 10) }),
    };
    setClient('$threadClient', client);
    seed(`/agents/tagihan/threads/${threadId}`, { agent: 'tagihan', thread: threadId });
    const w = await mountPage(ThreadPage);
    expect(client.listThreadMessages).toHaveBeenCalledWith({ threadId, beforeSeq: 61n, limit: 50 });
    expect(w.text()).not.toContain('m10');
    await button(w, 'thread.load_earlier').trigger('click');
    await flushPromises();
    expect(client.listThreadMessages).toHaveBeenLastCalledWith({ threadId, beforeSeq: 11n, limit: 50 });
    expect(w.text()).toContain('m10');
    expect(w.findAll('button').some(b => b.text().includes('thread.load_earlier'))).toBe(false);
    useThreadsStore().stopPolling();
    w.unmount();
  });

  it('shows Cancelling and hides Cancel run after a cancel until the run settles, still polling', async () => {
    vi.useFakeTimers({ toFake: ['setTimeout', 'clearTimeout'] });
    const threadId = 'Th3kP9wQ2mXr7LtV5nBcZ';
    const runId = 'Rn2wQ8mX4vL9tB3nC7kPq';
    const running = create(RunSchema, { id: runId, threadId, status: RunStatus.RUNNING, usage: {} });
    const thread = create(ThreadSchema, { id: threadId, projectId, agentId: other.id, kind: 'api', endUserLabel: 'API user ·…a91f', openRunStatus: RunStatus.RUNNING, runCount: 1n });
    const client = {
      listThreads: vi.fn().mockResolvedValue({ threads: [thread], nextPageToken: '' }),
      getThread: vi.fn().mockResolvedValue({ thread }),
      listRuns: vi.fn().mockResolvedValueOnce({ runs: [running], nextPageToken: '' }).mockResolvedValueOnce({ runs: [running], nextPageToken: '' }).mockResolvedValue({ runs: [create(RunSchema, { id: runId, threadId, status: RunStatus.CANCELLED, usage: {} })], nextPageToken: '' }),
      listThreadMessages: vi.fn().mockResolvedValueOnce({ messages: [create(ThreadMessageSchema, { seq: 1n, role: 'user', runId, message: { content: 'hi' } })] }).mockResolvedValue({ messages: [] }),
      cancelRun: vi.fn().mockResolvedValue({ run: running }),
    };
    setClient('$threadClient', client);
    seed(`/agents/tagihan/threads/${threadId}`, { agent: 'tagihan', thread: threadId });
    const w = await mountPage(ThreadPage);
    expect(w.text()).toContain('runstatus.running');
    await button(w, 'thread.cancel_run').trigger('click');
    await flushPromises();
    const dialog = w.findAll('dialog').find(d => d.text().includes('thread.cancel_body'))!;
    await dialog.findAll('button').find(b => b.text() === 'thread.cancel_run')!.trigger('click');
    await flushPromises();
    expect(client.cancelRun).toHaveBeenCalledWith({ runId });
    expect(w.text()).toContain('thread.cancelling');
    expect(w.findAll('button').some(b => b.text().includes('thread.cancel_run') && !b.element.closest('dialog'))).toBe(false);
    await vi.advanceTimersByTimeAsync(2_000);
    expect(w.text()).toContain('thread.cancelling');
    await vi.advanceTimersByTimeAsync(2_000);
    expect(client.listRuns).toHaveBeenCalledTimes(3);
    expect(w.text()).toContain('runstatus.cancelled');
    expect(w.text()).not.toContain('thread.cancelling');
    w.unmount();
  });

  it('says Unpriced for an unpriced run instead of $0.00, and names a failed run\'s reason with a fix link', async () => {
    setKnownKeys('apperror.AGT006');
    const threadId = 'Th8uK3pQ9mXr4StV8nBcW';
    const thread = create(ThreadSchema, { id: threadId, projectId, agentId: other.id, kind: 'dm', endUserLabel: 'Sari', runCount: 2n, unpricedRunCount: 2n });
    const runOf = (id: string, over: Record<string, unknown>) => create(RunSchema, { id, threadId, status: RunStatus.COMPLETED, usage: { inputTokens: 800n, outputTokens: 76n }, startedAt: { seconds: 1n }, ...over });
    const said = (seq: bigint, runId: string) => create(ThreadMessageSchema, { seq, role: 'user', status: 'consumed', runId, message: { content: 'halo' } });
    setClient('$threadClient', {
      listThreads: vi.fn().mockResolvedValue({ threads: [thread], nextPageToken: '' }),
      getThread: vi.fn().mockResolvedValue({ thread }),
      listRuns: vi.fn().mockResolvedValue({ runs: [runOf('Rn2wQ8mX4vZ9tB3nC7kPq', {}), runOf('Rn5tH2kW8pQ3mXv7ZcB4n', { status: RunStatus.FAILED, errorCode: 'AGT006' })], nextPageToken: '' }),
      listThreadMessages: vi.fn().mockResolvedValue({ messages: [said(1n, 'Rn2wQ8mX4vZ9tB3nC7kPq'), said(2n, 'Rn5tH2kW8pQ3mXv7ZcB4n')] }),
    });
    seed(`/agents/tagihan/threads/${threadId}`, { agent: 'tagihan', thread: threadId });
    const w = await mountPage(ThreadPage);
    await flushPromises();
    expect(w.text()).toContain('thread.summary|{"runs":2,"cost":"thread.unpriced"}');
    expect(w.text()).not.toContain('$0.00');
    expect(w.text()).toContain('runstatus.detail_reason|{"reason":"apperror.AGT006","code":"AGT006"}');
    const fix = w.findAllComponents(RouterLinkStub).find(l => l.text() === 'run.fix_configure')!;
    expect(fix.props('to')).toBe('/o/acme/projects/rumah/agents/tagihan');
    w.unmount();
  });

  it('labels channel messages no turn took as skipped, with the reason', async () => {
    const threadId = 'Th7sK2pQ9mXr4LtV8nBcW';
    const thread = create(ThreadSchema, { id: threadId, projectId, agentId: other.id, kind: 'dm', endUserLabel: 'Budi', runCount: 0n });
    const said = (seq: bigint, content: string, skipReason = '') => create(ThreadMessageSchema, { seq, role: 'user', status: 'consumed', skipReason, speakerLabel: 'Budi', message: { content } });
    setClient('$threadClient', {
      listThreads: vi.fn().mockResolvedValue({ threads: [thread], nextPageToken: '' }),
      getThread: vi.fn().mockResolvedValue({ thread }),
      listRuns: vi.fn().mockResolvedValue({ runs: [], nextPageToken: '' }),
      listThreadMessages: vi.fn().mockResolvedValue({ messages: [said(1n, 'kemarin', 'stale'), said(2n, 'lagi', 'sender_rate'), said(3n, 'halo'), said(4n, 'baru', 'quota')] }),
    });
    seed(`/agents/tagihan/threads/${threadId}`, { agent: 'tagihan', thread: threadId });
    const w = await mountPage(ThreadPage);
    await flushPromises();
    const headers = w.findAll('.chat-header');
    expect(headers.map(h => h.find('.badge').exists() ? h.get('.badge').text() : '')).toEqual(['thread.skipped_stale', 'thread.skipped_sender_rate', '', 'thread.skipped_other']);
    w.unmount();
  });

  it('shows each speaker, run dividers, tool chips and decided approvals read-only, with the facts', async () => {
    vi.useFakeTimers({ now: new Date(2026, 10, 5, 12), toFake: ['Date'] });
    seed('/agents/yasaku-keuangan/threads/thr_grp3Kd9Q', { agent: 'yasaku-keuangan', thread: 'thr_grp3Kd9Q' });
    const w = await mountPage(ThreadPage, { attachTo: document.body });
    expect(w.get('h1').text()).toBe('Keuangan Rumah');
    expect(w.text()).toContain('thread.summary|{"runs":4,"cost":"< $0.01"}');
    expect(w.findAll('[title="$0.0054"]')).toHaveLength(2);
    const log = w.get('[role="log"]');
    expect(log.findAll('.chat-start .chat-header').map(h => h.text().split(' ')[0])).toEqual(['Budi', 'Sari', 'Sari']);
    expect(log.text()).toContain('thread.photo_placeholder');
    expect(log.findAllComponents(RouterLinkStub).map(l => l.props('to') as string).filter(to => to.includes('/runs/'))).toEqual(['/runs/run_6Hy2NfQs4TbW', '/runs/run_2Bn6WqZr8YtK', '/runs/run_4Fh8RmTq2LxW'].map(r => `/o/acme/projects/rumah/agents/yasaku-keuangan${r}`));
    expect(log.text()).toContain('approvalcard.approved|{"by":"Sari"} · approvalcard.via_whatsapp_reply|{"reply":"ya"}');
    expect(log.findAll('p.divider').map(p => p.text())).toHaveLength(2);
    expect(log.text()).toContain('approvalcard.expired');
    expect(log.findAll('section button').some(b => b.text().includes('approvalcard.approve_run'))).toBe(false);
    expect(w.get('aside').text()).toContain('Budi');
    expect(w.get('aside').getComponent(RouterLinkStub).props('to')).toBe('/o/acme/projects/rumah/end-users/eu_budi1');
    const th = useThreadsStore().byId('thr_grp3Kd9Q')!;
    const live = th.items;
    await button(w, 'thread.cancel_run').trigger('click');
    await flushPromises();
    const dialog = w.findAll('dialog').find(d => d.text().includes('thread.cancel_body'))!;
    expect((dialog.element as HTMLDialogElement).open).toBe(true);
    th.items = live.map(i => (i.kind === 'run' ? { ...i, run: { ...i.run, status: 'completed' as const } } : i));
    await flushPromises();
    expect((dialog.element as HTMLDialogElement).open).toBe(false);
    th.items = live;
    await flushPromises();
    await button(w, 'thread.cancel_run').trigger('click');
    await flushPromises();
    await dialog.findAll('button').find(b => b.text() === 'thread.cancel_run')!.trigger('click');
    await flushPromises();
    expect(useThreadsStore().byId('thr_grp3Kd9Q')!.status).toBe('cancelled');
    w.unmount();
  });

  it('shows who must answer an open approval and is a 404 for an unknown thread', async () => {
    seed('/agents/yasaku-keuangan/threads/thr_dm8Kq2Wx', { agent: 'yasaku-keuangan', thread: 'thr_dm8Kq2Wx' });
    const w = await mountPage(ThreadPage);
    expect(w.get('[role="log"]').text()).toContain('approvalcard.waiting_for|{"name":"Budi"}');
    expect(w.get('aside').text()).toContain('Simpan Rp40.000 dari Cash?');
    const open = useThreadsStore().byId('thr_dm8Kq2Wx')!.items.find(i => i.kind === 'approval' && i.approval.status === 'pending')!;
    if (open.kind === 'approval') {
      open.approval.title = 'web_tools · http_request';
    }
    await flushPromises();
    expect(w.get('aside').text(), 'the built-in web tools heading is labeled like the approval card').toContain('approvalcard.web_tools · http_request');
    route.params = { ...route.params, thread: 'gone' };
    await flushPromises();
    expect(w.text()).toContain('error.thread_not_found');
    setActivePinia(createPinia());
    seed('/agents/yasaku-keuangan/threads/nope', { agent: 'yasaku-keuangan', thread: 'nope' });
    const errorHandler = vi.fn();
    await mountPage(ThreadPage, { global: { config: { errorHandler } } });
    expect(errorHandler.mock.calls[0]![0]).toMatchObject({ statusCode: 404 });
  });
});
