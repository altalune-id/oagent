import { create } from '@bufbuild/protobuf';
import { timestampFromDate } from '@bufbuild/protobuf/wkt';
import { createPinia, setActivePinia } from 'pinia';
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest';
import { RunSchema, RunStatus, ThreadMessageSchema, ThreadSchema } from '#gen/thread/v1/thread_pb';
import { connectError, setClient, setKnownKeys } from '#test/nuxt-globals';
import { useAgentsStore } from './agents';
import { idlePollIntervalMs, messagePageSize, pollIntervalMs, useThreadsStore } from './threads';

const agentId = 'Ag7pQ2wXk9LmT4vNc8RbZ';
const projectId = 'x6MH9WPWjktMwCBKHy4pF';
const threadId = 'Th3kP9wQ2mXr7LtV5nBcZ';
const runId = 'Rn2wQ8mX4vL9tB3nC7kPq';
const at = (min: number) => timestampFromDate(new Date(Date.UTC(2026, 10, 5, 5, min)));

const thread = (over = {}) => create(ThreadSchema, { id: threadId, projectId, agentId, kind: 'dm', endUserLabel: 'WhatsApp ·…5521', lastActivityAt: at(1), openRunStatus: RunStatus.RUNNING, runCount: 1n, lastSeq: 2n, ...over });
const run = (over = {}) => create(RunSchema, { id: runId, threadId, status: RunStatus.RUNNING, attempt: 1, agentVersion: 3, usage: { inputTokens: 0n, outputTokens: 0n }, startedAt: at(1), ...over });
const userMsg = create(ThreadMessageSchema, { seq: 1n, role: 'user', message: { role: 'user', content: 'Catat makan siang 25 ribu' }, status: 'consumed', runId, speakerLabel: 'WhatsApp ·…5521', createdAt: at(1) });
const callMsg = create(ThreadMessageSchema, { seq: 2n, role: 'assistant', message: { role: 'assistant', toolCalls: [{ id: 'call_1', type: 'function', function: { name: 'yasaku__record_expense', arguments: '{"amount":25000}' } }] }, status: 'consumed', runId, createdAt: at(1) });
const resultMsg = create(ThreadMessageSchema, { seq: 3n, role: 'tool', toolCallId: 'call_1', message: { role: 'tool', content: '{"saved":true}' }, status: 'consumed', runId, createdAt: at(1) });
const replyMsg = create(ThreadMessageSchema, { seq: 4n, role: 'assistant', message: { role: 'assistant', content: 'Tercatat.' }, status: 'consumed', runId, createdAt: at(2) });

function client(over: Record<string, unknown> = {}) {
  const c = {
    listThreads: vi.fn().mockResolvedValueOnce({ threads: [thread()], nextPageToken: 'p2' }).mockResolvedValue({ threads: [thread({ id: 'Th8vN4cR2kP7wQ9mXt3Lb', kind: 'api', endUserLabel: 'API user ·…a91f', openRunStatus: RunStatus.UNSPECIFIED })], nextPageToken: '' }),
    getThread: vi.fn().mockResolvedValue({ thread: thread({ endUserLabel: 'WhatsApp +62 812-3456-5521' }) }),
    listRuns: vi.fn().mockResolvedValueOnce({ runs: [run()], nextPageToken: '' }).mockResolvedValueOnce({ runs: [run()], nextPageToken: '' }).mockResolvedValue({ runs: [run({ status: RunStatus.COMPLETED, latencyMs: 4200n, costMicros: 782n, usage: { inputTokens: 1204n, outputTokens: 188n, estimated: true } })], nextPageToken: '' }),
    listThreadMessages: vi.fn().mockResolvedValueOnce({ messages: [userMsg, callMsg] }).mockResolvedValueOnce({ messages: [] }).mockResolvedValueOnce({ messages: [resultMsg, replyMsg] }).mockResolvedValue({ messages: [] }),
    getRun: vi.fn().mockResolvedValueOnce({ run: run() }).mockResolvedValue({ run: run({ status: RunStatus.COMPLETED, latencyMs: 4200n, costMicros: 782n, usage: { inputTokens: 1204n, outputTokens: 188n, estimated: true } }) }),
    cancelRun: vi.fn().mockResolvedValue({ run: run({ status: RunStatus.CANCELLED }) }),
    ...over,
  };
  setClient('$threadClient', c);
  return c;
}

describe('useThreadsStore on ThreadService', () => {
  beforeEach(() => {
    setActivePinia(createPinia());
    useAgentsStore().items = [{ id: agentId, projectId, slug: 'yasaku', name: 'Yasaku', description: '' }];
  });

  afterEach(() => {
    vi.useRealTimers();
  });

  it('lists the agent\'s threads and pages with the cursor', async () => {
    const c = client();
    const store = useThreadsStore();
    await store.load(agentId, false);
    expect(c.listThreads).toHaveBeenCalledWith({ projectId, agentId, pageToken: '' });
    expect(store.threads.map(t => [t.kind, t.title, t.status])).toEqual([['whatsapp_dm', 'WhatsApp ·…5521', 'running']]);
    expect(store.cursor).toBe('p2');
    await store.loadMore(agentId);
    expect(c.listThreads).toHaveBeenLastCalledWith({ projectId, agentId, pageToken: 'p2' });
    expect(store.threads.map(t => [t.kind, t.status])).toEqual([['whatsapp_dm', 'running'], ['api', undefined]]);
    expect(store.cursor).toBe('');
    await store.loadMore(agentId);
    expect(c.listThreads).toHaveBeenCalledTimes(2);
  });

  it('never keeps a phone number in a thread or speaker label', async () => {
    client();
    const store = useThreadsStore();
    await store.load(agentId, false);
    await store.open(threadId);
    const th = store.byId(threadId)!;
    expect(th.title).toBe('WhatsApp …5521');
    const labels = [th.title, ...th.people.map(p => p.name), ...th.items.flatMap(i => (i.kind === 'user' ? [i.speaker ?? ''] : []))];
    expect(labels.filter(l => /\d{5,}/.test(l.replace(/\D/g, '')))).toEqual([]);
    store.stopPolling();
  });

  it('opens on the newest messages, folds the tool result under its call, and polls every 2 s while a run runs, then every 10 s', async () => {
    vi.useFakeTimers();
    const c = client();
    const store = useThreadsStore();
    await store.load(agentId, false);
    await store.open(threadId);
    expect(c.listThreadMessages).toHaveBeenCalledWith({ threadId, beforeSeq: 3n, limit: messagePageSize });
    expect(store.polling()).toBe(true);
    expect(store.byId(threadId)!.items.map(i => i.kind)).toEqual(['user', 'tool', 'run']);
    await vi.advanceTimersByTimeAsync(pollIntervalMs);
    expect(c.listThreadMessages).toHaveBeenLastCalledWith({ threadId, afterSeq: 2n, limit: 200 });
    await vi.advanceTimersByTimeAsync(pollIntervalMs);
    const th = store.byId(threadId)!;
    expect(th.items.map(i => i.kind)).toEqual(['user', 'tool', 'agent', 'run']);
    expect(th.items[1]).toMatchObject({ name: 'yasaku__record_expense', args: { amount: 25000 }, result: '{"saved":true}', state: 'done' });
    expect(th.items[3]).toMatchObject({ run: { status: 'completed', seconds: 4.2, tokens: 1392, estimated: true, unpriced: false, costCents: 0.0782 } });
    expect(th.status).toBe('completed');
    const reads = c.listThreadMessages.mock.calls.length;
    await vi.advanceTimersByTimeAsync(pollIntervalMs * 3);
    expect(c.listThreadMessages).toHaveBeenCalledTimes(reads);
    await vi.advanceTimersByTimeAsync(idlePollIntervalMs);
    expect(c.listThreadMessages).toHaveBeenCalledTimes(reads + 1);
    expect(store.polling()).toBe(true);
    store.stopPolling();
    expect(store.polling()).toBe(false);
  });

  it('shows the thread totals from the server, not a sum of the loaded runs', async () => {
    vi.useFakeTimers();
    client({ getThread: vi.fn().mockResolvedValue({ thread: thread({ runCount: 412n, usage: { inputTokens: 900_000n, outputTokens: 1000n, cacheReadTokens: 50n }, costMicros: 1_234_567n, unpricedRunCount: 3n }) }) });
    const store = useThreadsStore();
    await store.load(agentId, false);
    await store.open(threadId);
    expect(store.byId(threadId)).toMatchObject({ runs: 412, tokens: 901_050, costCents: 123.4567, unpricedRuns: 3 });
    store.stopPolling();
  });

  it('loads earlier messages before the oldest one loaded, until a short page', async () => {
    vi.useFakeTimers();
    const page = (from: number, n: number) => Array.from({ length: n }, (_, i) => create(ThreadMessageSchema, { seq: BigInt(from + i), role: 'user', message: { role: 'user', content: `m${from + i}` }, status: 'consumed', createdAt: at(1) }));
    const c = client({
      getThread: vi.fn().mockResolvedValue({ thread: thread({ lastSeq: 120n, openRunStatus: RunStatus.UNSPECIFIED }) }),
      listRuns: vi.fn().mockResolvedValue({ runs: [], nextPageToken: '' }),
      listThreadMessages: vi.fn().mockResolvedValueOnce({ messages: page(71, 50) }).mockResolvedValueOnce({ messages: page(21, 50) }).mockResolvedValueOnce({ messages: page(1, 20) }),
    });
    const store = useThreadsStore();
    await store.load(agentId, false);
    await store.open(threadId);
    expect(store.olderSeq[threadId]).toBe(71n);
    const keys = store.byId(threadId)!.items.map(i => i.id);
    await store.loadOlder(threadId);
    expect(c.listThreadMessages).toHaveBeenLastCalledWith({ threadId, beforeSeq: 71n, limit: messagePageSize });
    expect(store.byId(threadId)!.items.map(i => i.id).slice(50)).toEqual(keys);
    await store.loadOlder(threadId);
    expect(store.byId(threadId)!.items).toHaveLength(120);
    expect(store.olderSeq[threadId]).toBe(0n);
    await store.loadOlder(threadId);
    expect(c.listThreadMessages).toHaveBeenCalledTimes(3);
    store.stopPolling();
  });

  it('shows a failed earlier page apart from the thread', async () => {
    vi.useFakeTimers();
    setKnownKeys('error.load_thread');
    const full = Array.from({ length: 50 }, (_, i) => create(ThreadMessageSchema, { seq: BigInt(i + 10), role: 'user', message: { content: 'x' }, createdAt: at(1) }));
    client({ listThreadMessages: vi.fn().mockResolvedValueOnce({ messages: full }).mockRejectedValue(new Error('offline')) });
    const store = useThreadsStore();
    await store.load(agentId, false);
    await store.open(threadId);
    await store.loadOlder(threadId);
    expect([store.olderError?.message, store.error, store.olderLoading]).toEqual(['error.load_thread', null, false]);
    store.stopPolling();
  });

  it('keeps an earlier page loaded while a poll that started before it lands', async () => {
    vi.useFakeTimers();
    const page = (from: number, n: number) => Array.from({ length: n }, (_, i) => create(ThreadMessageSchema, { seq: BigInt(from + i), role: 'user', message: { content: `m${from + i}` }, createdAt: at(1) }));
    let land!: (v: unknown) => void;
    const c = client({
      getThread: vi.fn().mockResolvedValue({ thread: thread({ lastSeq: 60n, openRunStatus: RunStatus.UNSPECIFIED }) }),
      listRuns: vi.fn().mockResolvedValue({ runs: [], nextPageToken: '' }),
      listThreadMessages: vi.fn()
        .mockResolvedValueOnce({ messages: page(11, 50) })
        .mockImplementationOnce(() => new Promise((resolve) => {
          land = resolve;
        }))
        .mockResolvedValueOnce({ messages: page(1, 10) })
        .mockResolvedValue({ messages: [] }),
    });
    const store = useThreadsStore();
    await store.load(agentId, false);
    await store.open(threadId);
    await vi.advanceTimersByTimeAsync(idlePollIntervalMs);
    await store.loadOlder(threadId);
    land({ messages: page(61, 1) });
    await vi.advanceTimersByTimeAsync(0);
    expect(store.byId(threadId)!.items).toHaveLength(61);
    expect(c.listThreadMessages).toHaveBeenCalledTimes(3);
    store.stopPolling();
  });

  it('drops a poll for a thread left behind, so only the open thread keeps polling', async () => {
    vi.useFakeTimers();
    const other = 'Th9zZ9zZ9zZ9zZ9zZ9zZ9';
    let land!: (v: unknown) => void;
    const c = client({
      getThread: vi.fn().mockImplementation(({ threadId: id }) => Promise.resolve({ thread: thread({ id, openRunStatus: RunStatus.UNSPECIFIED }) })),
      listRuns: vi.fn().mockResolvedValue({ runs: [], nextPageToken: '' }),
      listThreadMessages: vi.fn()
        .mockResolvedValueOnce({ messages: [] })
        .mockImplementationOnce(() => new Promise((resolve) => {
          land = resolve;
        }))
        .mockResolvedValue({ messages: [] }),
    });
    const store = useThreadsStore();
    await store.load(agentId, false);
    await store.open(threadId);
    await vi.advanceTimersByTimeAsync(idlePollIntervalMs);
    store.stopPolling();
    await store.open(other);
    land({ messages: [] });
    await vi.advanceTimersByTimeAsync(idlePollIntervalMs * 3);
    const polledIds = c.listThreadMessages.mock.calls.slice(3).map(([req]) => req.threadId);
    expect(polledIds).toEqual([other, other, other]);
    store.stopPolling();
    await store.open(threadId);
    store.stopPolling();
    await vi.advanceTimersByTimeAsync(idlePollIntervalMs * 2);
    expect(c.listThreadMessages.mock.calls.slice(-1)[0]![0].threadId).toBe(threadId);
  });

  it('cancels a running run and shows its new status', async () => {
    vi.useFakeTimers();
    const c = client();
    const store = useThreadsStore();
    await store.load(agentId, false);
    await store.open(threadId);
    await store.cancelRun(threadId, runId, 'Ann');
    expect(c.cancelRun).toHaveBeenCalledWith({ runId });
    expect(store.byId(threadId)!.status).toBe('cancelled');
    expect(store.byId(threadId)!.items.at(-1)).toMatchObject({ kind: 'run', run: { status: 'cancelled', unpriced: true } });
    store.stopPolling();
  });

  it('refreshes an idle thread: a new message rereads its runs and totals, and a cancel for an unloaded thread changes no thread', async () => {
    vi.useFakeTimers();
    const fresh = create(ThreadMessageSchema, { seq: 3n, role: 'user', message: { role: 'user', content: 'lagi' }, status: 'pending', createdAt: at(4) });
    const c = client({
      getThread: vi.fn().mockResolvedValueOnce({ thread: thread({ openRunStatus: RunStatus.UNSPECIFIED }) }).mockResolvedValue({ thread: thread({ runCount: 2n, costMicros: 20_000n }) }),
      listRuns: vi.fn().mockResolvedValueOnce({ runs: [run({ status: RunStatus.COMPLETED })], nextPageToken: '' }).mockResolvedValue({ runs: [run({ id: 'Rn9wQ8mX4vL9tB3nC7kPz', status: RunStatus.RUNNING, startedAt: at(4) }), run({ status: RunStatus.COMPLETED })], nextPageToken: '' }),
      listThreadMessages: vi.fn().mockResolvedValueOnce({ messages: [userMsg, callMsg] }).mockResolvedValueOnce({ messages: [] }).mockResolvedValueOnce({ messages: [fresh] }).mockResolvedValue({ messages: [] }),
    });
    const store = useThreadsStore();
    await store.load(agentId, false);
    await store.open(threadId);
    expect(store.polling()).toBe(true);
    await vi.advanceTimersByTimeAsync(idlePollIntervalMs);
    expect(c.listRuns).toHaveBeenCalledTimes(1);
    await vi.advanceTimersByTimeAsync(idlePollIntervalMs);
    expect(c.listRuns).toHaveBeenLastCalledWith({ threadId, pageSize: 50 });
    expect(store.byId(threadId)).toMatchObject({ status: 'running', runs: 2, costCents: 2 });
    expect(store.byId(threadId)!.items.at(-1)).toMatchObject({ kind: 'user', text: 'lagi' });
    store.stopPolling();
    const before = store.threads.map(t => t.id);
    await store.cancelRun('ThUnknown2345678923xyz', runId, 'Ann');
    expect(c.cancelRun).toHaveBeenCalledWith({ runId });
    expect(store.threads.map(t => t.id)).toEqual(before);
  });

  it('shows list and thread failures, keeps polling after a failed poll, and skips a missing thread', async () => {
    vi.useFakeTimers();
    setKnownKeys('apperror.GEN900');
    const c = client({ listThreads: vi.fn().mockRejectedValue(connectError('GEN900')), listThreadMessages: vi.fn().mockResolvedValueOnce({ messages: [userMsg, callMsg] }).mockRejectedValue(new Error('offline')) });
    const store = useThreadsStore();
    await store.load(agentId, false);
    expect(store.error).toEqual({ message: 'apperror.GEN900', reference: 'error.ref|{"id":"req-1"}' });
    await store.open(threadId);
    await vi.advanceTimersByTimeAsync(pollIntervalMs);
    expect(store.error).toEqual({ message: 'error.load_thread' });
    expect(store.polling()).toBe(true);
    store.stopPolling();
    c.getThread.mockResolvedValueOnce({});
    await store.open('ThUnknown2345678923xyz');
    expect(store.byId('ThUnknown2345678923xyz')).toBeUndefined();
    c.getThread.mockRejectedValueOnce(new Error('offline'));
    await store.open(threadId);
    expect(store.error).toEqual({ message: 'error.load_thread' });
    store.stopPolling();
  });

  it('pages an agent\'s runs 50 at a time and appends the next page', async () => {
    const c = client({ listRuns: vi.fn().mockResolvedValueOnce({ runs: [run()], nextPageToken: 'r2' }).mockResolvedValueOnce({ runs: [run(), run({ id: 'Rn9wQ8mX4vL9tB3nC7kPz' })], nextPageToken: '' }) });
    const store = useThreadsStore();
    await store.loadAgentRuns(agentId, false);
    expect(c.listRuns).toHaveBeenCalledWith({ projectId, agentId, pageSize: 50 });
    expect(store.runsCursor).toBe('r2');
    await store.loadMoreRuns(agentId);
    expect(c.listRuns).toHaveBeenLastCalledWith({ projectId, agentId, pageSize: 50, pageToken: 'r2' });
    expect(store.runs.map(r => r.id)).toEqual([runId, 'Rn9wQ8mX4vL9tB3nC7kPz']);
    expect(store.runsCursor).toBe('');
    await store.loadMoreRuns(agentId);
    expect(c.listRuns).toHaveBeenCalledTimes(2);
  });

  it('loads one run with its thread and only the messages that run took or wrote', async () => {
    const other = create(ThreadMessageSchema, { seq: 5n, role: 'user', message: { role: 'user', content: 'nanti' }, status: 'pending', createdAt: at(3) });
    const c = client({
      getRun: vi.fn().mockResolvedValue({ run: run({ status: RunStatus.COMPLETED, attempt: 2, agentVersion: 4, latencyMs: 4200n, costMicros: 782n, endedAt: at(2), usage: { inputTokens: 1204n, outputTokens: 188n } }) }),
      listThreadMessages: vi.fn().mockResolvedValue({ messages: [userMsg, callMsg, resultMsg, replyMsg, other] }),
    });
    const store = useThreadsStore();
    await store.loadRun(runId);
    expect(c.getRun).toHaveBeenCalledWith({ runId });
    expect(c.getThread).toHaveBeenCalledWith({ threadId });
    const view = store.runView!;
    expect(view).toMatchObject({ attempt: 2, agentVersion: 4, endedAt: new Date(Date.UTC(2026, 10, 5, 5, 2)), run: { id: runId, threadId, status: 'completed', seconds: 4.2, tokens: 1392 }, thread: { id: threadId } });
    expect(view.thread!.title).not.toMatch(/3456/);
    expect(view.items.map(i => i.kind)).toEqual(['user', 'tool', 'agent']);
    expect(store.runLoading).toBe(false);
  });

  it('shows a run that fails to load, and a missing or unknown run as none', async () => {
    setKnownKeys('error.load_run');
    client({ getRun: vi.fn().mockRejectedValueOnce(new Error('offline')).mockResolvedValue({}) });
    const store = useThreadsStore();
    await store.loadRun(runId);
    expect([store.runView, store.runError?.message]).toEqual([null, 'error.load_run']);
    await store.loadRun(runId);
    expect([store.runView, store.runError]).toEqual([null, null]);
    client({ getRun: vi.fn().mockRejectedValue(connectError('RUN001')) });
    await useThreadsStore().loadRun(runId);
    expect([store.runView, store.runError]).toEqual([null, null]);
  });

  it('keeps the sample agent on samples, with no RPC, and a load-more failure shows', async () => {
    const c = client();
    const store = useThreadsStore();
    await store.load(agentId, true);
    await store.open('thr_grp3Kd9Q');
    expect(c.listThreads).not.toHaveBeenCalled();
    expect(c.getThread).not.toHaveBeenCalled();
    expect(store.threads.length).toBeGreaterThan(0);
    await store.load(agentId, false);
    c.listThreads.mockRejectedValue(new Error('offline'));
    await store.loadMore(agentId);
    expect(store.error).toEqual({ message: 'error.load_threads' });
  });
});
