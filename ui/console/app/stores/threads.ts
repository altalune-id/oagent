import type { ShownError } from '#base/lib/apperror/message';
import type { ApprovalRequest } from '~/stores/approvals';
import { timestampDate } from '@bufbuild/protobuf/wkt';
import { useErrorMessage } from '#base/composables/useErrorMessage';
import { errorCode } from '#base/lib/apperror/message';
import { toItems, toRunSummary, toThread } from '~/components/thread/fromWire';
import { sampleRuns, sampleThreads } from '~/preview/samples';
import { useAgentsStore } from './agents';

export const pollIntervalMs = 2_000;
export const idlePollIntervalMs = 10_000;
export const messagePageSize = 50;
const pageSize = 200;
const runsPageSize = 50;

export type RunStatus = 'running' | 'awaiting_approval' | 'completed' | 'failed' | 'cancelled' | 'interrupted' | 'limit_reached' | 'expired';

export interface RunSummary {
  id: string;
  threadId: string;
  threadTitle: string;
  status: RunStatus;
  detail?: { key: string, params?: Record<string, string> };
  personId?: string;
  personDeleted?: boolean;
  startedAt: Date;
  seconds: number;
  tokens: number;
  embeddingTokens?: number;
  helperTokens?: number;
  transcriptionSeconds?: number;
  webSearchCalls?: number;
  retrieveCalls?: number;
  retrieveMs?: number;
  retrievePassages?: number;
  costCents: number;
  unpriced?: boolean;
  estimated?: boolean;
  draft?: boolean;
}

export interface RunView {
  run: RunSummary;
  attempt: number;
  agentVersion: number;
  endedAt?: Date;
  thread?: ThreadDetail;
  items: TranscriptItem[];
}

export type ToolState = 'running' | 'done' | 'preview' | 'failed' | 'awaiting' | 'rejected';

export interface Photo {
  name: string;
  url: string;
}

export type SkipReason = 'stale' | 'sender_rate' | 'other';

export interface VoiceNote {
  status?: 'done' | 'failed' | 'skipped';
  text?: string;
  seconds?: number;
  reason?: string;
}

export type TranscriptItem
  = | { id: number, kind: 'user', text: string, speaker?: string, speakerId?: string, photo?: Photo, photoPlaceholder?: boolean, voice?: VoiceNote, deleted?: boolean, skipped?: SkipReason, at?: Date }
    | { id: number, kind: 'agent', text: string, streaming: boolean, failed?: boolean, at?: Date }
    | { id: number, kind: 'tool', name: string, args: Record<string, unknown>, result?: unknown, state: ToolState }
    | { id: number, kind: 'approval', approval: ApprovalRequest }
    | { id: number, kind: 'notice', key: string, params?: Record<string, string> }
    | { id: number, kind: 'run', run: RunSummary };

export type ThreadKind = 'whatsapp_dm' | 'whatsapp_group' | 'api' | 'try' | 'widget' | 'openai';

export interface ThreadSummary {
  id: string;
  title: string;
  kind: ThreadKind;
  people: { name: string, endUserId?: string, deleted?: boolean }[];
  lastSpeaker: string;
  lastSpeakerId?: string;
  lastDeleted?: boolean;
  lastText: string;
  status?: RunStatus;
  createdAt: Date;
  updatedAt: Date;
  runs: number;
  tokens: number;
  costCents: number;
  unpricedRuns?: number;
}

export interface ThreadDetail extends ThreadSummary {
  items: TranscriptItem[];
}

// useThreadsStore reads an agent's threads through ThreadService; the sample agent keeps its sample conversations.
export const useThreadsStore = defineStore('threads', () => {
  const threads = ref<ThreadDetail[]>([]);
  const runs = ref<RunSummary[]>([]);
  const loading = ref(false);
  const error = ref<ShownError | null>(null);
  const cursor = ref('');
  const errorMessage = useErrorMessage();
  const agents = useAgentsStore();
  const { $threadClient: client, $i18n } = useNuxtApp();
  // shortcut: labels render in the locale active when a thread loads; a locale switch shows them on the next load.
  const t = (key: string, params?: Record<string, unknown>) => $i18n.t(key, params ?? {});
  let loadedFor = '';
  let sampled = false;
  let timer: ReturnType<typeof setTimeout> | undefined;
  let polled = '';
  const cancelAsked = ref<string[]>([]);
  const runView = ref<RunView | null>(null);
  const hasThreads = ref<Record<string, boolean>>({});
  const runsLoading = ref(false);
  const runsError = ref<ShownError | null>(null);
  const runsCursor = ref('');
  const olderSeq = ref<Record<string, bigint>>({});
  const olderLoading = ref(false);
  const olderError = ref<ShownError | null>(null);
  const runLoading = ref(false);
  const runError = ref<ShownError | null>(null);
  const lastSeq = new Map<string, bigint>();
  const wireMessages = new Map<string, Awaited<ReturnType<typeof client.listThreadMessages>>['messages']>();

  function projectOf(agentId: string) {
    return agents.items.find(a => a.id === agentId)?.projectId ?? '';
  }

  async function page(agentId: string, more: boolean) {
    const projectId = projectOf(agentId);
    const res = await client.listThreads({ projectId, agentId, pageToken: more ? cursor.value : '' });
    cursor.value = res.nextPageToken;
    return res.threads.map(th => toThread(th, t));
  }

  async function load(agentId: string, sample: boolean) {
    loading.value = true;
    error.value = null;
    stopPolling();
    try {
      sampled = sample;
      runsCursor.value = '';
      if (sample) {
        threads.value = sampleThreads();
        runs.value = sampleRuns();
        cursor.value = '';
      } else {
        threads.value = await page(agentId, false);
        runs.value = [];
      }
      loadedFor = agentId;
    } catch (e) {
      error.value = errorMessage(e, 'error.load_threads');
    } finally {
      loading.value = false;
    }
  }

  function ensureLoaded(agentId: string, sample: boolean) {
    return loadedFor === agentId ? Promise.resolve() : load(agentId, sample);
  }

  async function loadMore(agentId: string) {
    if (!cursor.value) {
      return;
    }
    loading.value = true;
    error.value = null;
    try {
      const next = await page(agentId, true);
      threads.value = [...threads.value, ...next.filter(n => !threads.value.some(t => t.id === n.id))];
    } catch (e) {
      error.value = errorMessage(e, 'error.load_threads');
    } finally {
      loading.value = false;
    }
  }

  function byId(id: string) {
    return threads.value.find(t => t.id === id);
  }

  function put(thread: ThreadDetail) {
    threads.value = threads.value.some(t => t.id === thread.id) ? threads.value.map(t => (t.id === thread.id ? thread : t)) : [...threads.value, thread];
  }

  function rebuild(threadId: string, threadRuns: RunSummary[]) {
    const thread = byId(threadId);
    if (!thread) {
      return;
    }
    const sorted = [...threadRuns].sort((a, b) => a.startedAt.getTime() - b.startedAt.getTime());
    const open = sorted.find(r => r.status === 'running' || r.status === 'awaiting_approval');
    put({ ...thread, items: toItems(wireMessages.get(threadId) ?? [], sorted, t), status: open?.status ?? sorted.at(-1)?.status });
  }

  // totals copies the server's run count, token and cost totals onto a loaded thread.
  function totals(threadId: string, th: ThreadDetail) {
    const thread = byId(threadId);
    if (thread) {
      put({ ...thread, runs: th.runs, tokens: th.tokens, costCents: th.costCents, unpricedRuns: th.unpricedRuns });
    }
  }

  // messagesAfter appends the messages newer than the last one loaded and returns how many arrived.
  async function messagesAfter(threadId: string) {
    const fresh: Awaited<ReturnType<typeof client.listThreadMessages>>['messages'] = [];
    const from = lastSeq.get(threadId) ?? 0n;
    let after = from;
    for (;;) {
      const res = await client.listThreadMessages({ threadId, afterSeq: after, limit: pageSize });
      fresh.push(...res.messages);
      after = res.messages.at(-1)?.seq ?? after;
      if (res.messages.length < pageSize) {
        break;
      }
    }
    wireMessages.set(threadId, [...(wireMessages.get(threadId) ?? []), ...fresh]);
    lastSeq.set(threadId, after);
    return after > from;
  }

  // newest loads the newest page of a thread's messages, and remembers where older ones start.
  async function newest(threadId: string, last: bigint) {
    const res = await client.listThreadMessages({ threadId, beforeSeq: last + 1n, limit: messagePageSize });
    wireMessages.set(threadId, res.messages);
    lastSeq.set(threadId, res.messages.at(-1)?.seq ?? last);
    setOlder(threadId, res.messages);
  }

  function setOlder(threadId: string, page: { seq: bigint }[]) {
    olderSeq.value = { ...olderSeq.value, [threadId]: page.length === messagePageSize ? page[0]!.seq : 0n };
  }

  // loadOlder prepends the page of messages before the oldest one loaded.
  async function loadOlder(threadId: string) {
    const before = olderSeq.value[threadId];
    if (!before || olderLoading.value || sampled) {
      return;
    }
    olderLoading.value = true;
    olderError.value = null;
    try {
      const res = await client.listThreadMessages({ threadId, beforeSeq: before, limit: messagePageSize });
      wireMessages.set(threadId, [...res.messages, ...(wireMessages.get(threadId) ?? [])]);
      setOlder(threadId, res.messages);
      rebuild(threadId, threadRuns(threadId));
    } catch (e) {
      olderError.value = errorMessage(e, 'error.load_thread');
    } finally {
      olderLoading.value = false;
    }
  }

  function threadRuns(threadId: string) {
    return runs.value.filter(r => r.threadId === threadId);
  }

  function stopPolling() {
    clearTimeout(timer);
    timer = undefined;
    polled = '';
  }

  function live(threadId: string) {
    return threadRuns(threadId).some(r => r.status === 'running' || r.status === 'awaiting_approval');
  }

  // schedule queues the next poll only while threadId is still the thread being polled.
  function schedule(threadId: string) {
    if (polled !== threadId) {
      return;
    }
    clearTimeout(timer);
    timer = setTimeout(() => void poll(threadId), threadRuns(threadId).some(r => r.status === 'running') ? pollIntervalMs : idlePollIntervalMs);
  }

  // poll appends new messages; when some arrived or a run is open, it rereads the newest runs, and the totals once messages arrived or a run ended.
  async function poll(threadId: string) {
    try {
      const open = live(threadId);
      const arrived = await messagesAfter(threadId);
      if (arrived || open) {
        const listed = await client.listRuns({ threadId, pageSize: runsPageSize });
        const title = byId(threadId)?.title ?? '';
        const fresh = new Map(listed.runs.map(r => [r.id, toRunSummary(r, title)]));
        runs.value = [...runs.value.filter(r => !fresh.has(r.id)), ...fresh.values()];
        if (arrived || !live(threadId)) {
          const got = await client.getThread({ threadId });
          if (got.thread) {
            totals(threadId, toThread(got.thread, t));
          }
        }
      }
      rebuild(threadId, threadRuns(threadId));
    } catch (e) {
      error.value = errorMessage(e, 'error.load_thread');
    }
    schedule(threadId);
  }

  // open reads a thread's newest messages and runs, then polls: every 2 s while a run is running, else every 10 s for new messages.
  async function open(threadId: string) {
    stopPolling();
    if (sampled) {
      return;
    }
    polled = threadId;
    error.value = null;
    try {
      const got = await client.getThread({ threadId });
      if (!got.thread) {
        return;
      }
      put(toThread(got.thread, t));
      const [listed] = await Promise.all([client.listRuns({ threadId, pageSize }), newest(threadId, got.thread.lastSeq)]);
      const mine = listed.runs.map(r => toRunSummary(r, byId(threadId)?.title ?? ''));
      runs.value = [...runs.value.filter(r => r.threadId !== threadId), ...mine];
      rebuild(threadId, mine);
      schedule(threadId);
    } catch (e) {
      error.value = errorMessage(e, 'error.load_thread');
    }
  }

  async function cancelRun(threadId: string, runId: string, by: string) {
    if (!sampled) {
      const res = await client.cancelRun({ runId });
      cancelAsked.value = [...cancelAsked.value, runId];
      if (res.run) {
        const run = toRunSummary(res.run, byId(threadId)?.title ?? '');
        runs.value = runs.value.map(r => (r.id === run.id ? run : r));
        rebuild(threadId, threadRuns(threadId));
      }
      return;
    }
    sampleCancel(threadId, runId, by);
  }

  function sampleCancel(threadId: string, runId: string, by: string) {
    const thread = byId(threadId);
    const run = runs.value.find(r => r.id === runId);
    if (run?.status === 'cancelled') {
      return;
    }
    if (run) {
      run.status = 'cancelled';
      run.detail = { key: 'runstatus.detail_cancelled', params: { name: by } };
    }
    if (thread) {
      thread.status = 'cancelled';
      thread.items = thread.items.map((i) => {
        if (i.kind === 'run' && i.run.id === runId) {
          return { ...i, run: { ...i.run, status: 'cancelled' } };
        }
        return i.kind === 'tool' && i.state === 'running' ? { ...i, state: 'failed' } : i;
      });
      thread.items.push({ id: Date.now(), kind: 'notice', key: 'try.stopped' });
    }
  }

  // checkHasThreads records whether someone has tried the agent in the console yet, for the setup steps; a failure counts as none.
  async function checkHasThreads(projectId: string, agentId: string) {
    try {
      const res = await client.listThreads({ projectId, agentId, kind: 'try', pageSize: 1 });
      hasThreads.value = { ...hasThreads.value, [agentId]: res.threads.length > 0 };
    } catch {
      hasThreads.value = { ...hasThreads.value, [agentId]: false };
    }
  }

  // loadAgentRuns lists an agent's runs, newest first, for the runs page; the sample agent keeps its sample runs.
  async function loadAgentRuns(agentId: string, sample: boolean) {
    await ensureLoaded(agentId, sample);
    if (sampled) {
      return;
    }
    runsLoading.value = true;
    runsError.value = null;
    try {
      const listed = await client.listRuns({ projectId: projectOf(agentId), agentId, pageSize: runsPageSize });
      runs.value = listed.runs.map(r => toRunSummary(r, byId(r.threadId)?.title ?? ''));
      runsCursor.value = listed.nextPageToken;
    } catch (e) {
      runsError.value = errorMessage(e, 'error.load_runs');
    } finally {
      runsLoading.value = false;
    }
  }

  // loadMoreRuns appends the agent's next page of runs.
  async function loadMoreRuns(agentId: string) {
    if (!runsCursor.value || sampled) {
      return;
    }
    runsLoading.value = true;
    runsError.value = null;
    try {
      const listed = await client.listRuns({ projectId: projectOf(agentId), agentId, pageSize: runsPageSize, pageToken: runsCursor.value });
      const seen = new Set(runs.value.map(r => r.id));
      runs.value = [...runs.value, ...listed.runs.filter(r => !seen.has(r.id)).map(r => toRunSummary(r, byId(r.threadId)?.title ?? ''))];
      runsCursor.value = listed.nextPageToken;
    } catch (e) {
      runsError.value = errorMessage(e, 'error.load_runs');
    } finally {
      runsLoading.value = false;
    }
  }

  // loadRun reads one run, its thread and the messages that run took or wrote.
  async function loadRun(runId: string) {
    runLoading.value = true;
    runError.value = null;
    try {
      const got = await client.getRun({ runId });
      if (!got.run) {
        runView.value = null;
        return;
      }
      const threadId = got.run.threadId;
      const [th] = await Promise.all([client.getThread({ threadId }), (wireMessages.delete(threadId), lastSeq.delete(threadId), messagesAfter(threadId))]);
      const thread = th.thread ? toThread(th.thread, t) : undefined;
      runView.value = {
        run: toRunSummary(got.run, thread?.title ?? ''),
        attempt: got.run.attempt,
        agentVersion: got.run.agentVersion,
        endedAt: got.run.endedAt ? timestampDate(got.run.endedAt) : undefined,
        thread,
        items: toItems((wireMessages.get(threadId) ?? []).filter(m => m.runId === runId), [], t),
      };
    } catch (e) {
      runView.value = null;
      runError.value = errorCode(e) === 'RUN001' ? null : errorMessage(e, 'error.load_run');
    } finally {
      runLoading.value = false;
    }
  }

  return { threads, runs, loading, error, cursor, load, loadMore, ensureLoaded, byId, open, cancelRun, cancelling: (runId: string) => cancelAsked.value.includes(runId), stopPolling, polling: () => !!timer, hasThreads, checkHasThreads, runsLoading, runsError, runsCursor, loadAgentRuns, loadMoreRuns, olderSeq, olderLoading, olderError, loadOlder, runView, runLoading, runError, loadRun };
});
