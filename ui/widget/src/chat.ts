import type { AgUiEvent } from '#base/lib/agui/sse';
import type { Api, Interrupt, RunBody, RunView } from './api';
import type { Chats } from './storage';
import type { Item } from './transcript';
import { reactive, readonly } from 'vue';

import { readEvents } from '#base/lib/agui/sse';
import { ApiError, createApi, pageSize, sanitizeConfig } from './api';
import { createSession, EndedError, IdentityError, RefusedError, SignInError, StaleError, TicketError, UnknownVisitorError } from './session';
import { createStore } from './storage';
import { maxSilence, watched } from './stream';
import { applyEvent, historyItems } from './transcript';

export interface ChatOptions {
  /** The widget's public id. */
  widget: string;
  /** Where oagent is served, with any base path. */
  baseUrl: string;
  /** Given, the visitor is signed in by the host page and never chats anonymously. */
  getToken?: () => Promise<string>;
  locale?: string;
  actor?: string;
  ticket?: string;
  /** True once the ticket is too old to send. */
  lapsed?: () => boolean;
  /** Reloads for a new ticket, keeping draft; false when the page will not. */
  newTicket?: (draft: string, clicked?: boolean) => boolean;
  fetch?: typeof fetch;
  storage?: Storage;
  /** Where online, offline and storage events come from; the window by default. */
  events?: EventTarget;
  sleep?: (ms: number) => Promise<void>;
  now?: () => number;
  emit?: (name: ChatEvent, detail: Record<string, unknown>) => void;
}

export type ChatEvent = 'ready' | 'session' | 'message' | 'tool';

export type ChatStatus = 'loading' | 'greeting' | 'idle' | 'streaming' | 'tool' | 'approval' | 'failed' | 'stopped'
  | 'daily_cap' | 'signin' | 'ended' | 'unavailable';

type Phase = Exclude<ChatStatus, 'greeting' | 'idle' | 'tool'> | 'ready';

export interface ChatState {
  readonly status: ChatStatus;
  offline: boolean;
  items: Item[];
  approvals: Interrupt[];
  canRetry: boolean;
  /** When the server said to try again, in epoch milliseconds. */
  retryAt?: number;
  hasPrevious: boolean;
  config?: Record<string, unknown>;
  /** The server's opaque name for the visitor, so a page can tell that it changed. */
  identity?: string;
  /** True while nobody can say who is at the page, so nothing of the last visitor shows. */
  unknown: boolean;
  /** Counts the logouts seen. */
  left: number;
}

interface Request { body: RunBody; key: string; }

const maxPolls = 60;
const maxWait = 10_000;
const stopWait = 5000;
// NOTE: crypto.randomUUID is missing on a plain http host page.
function randomId(): string {
  return Array.from(crypto.getRandomValues(new Uint8Array(16)), byte => byte.toString(16).padStart(2, '0')).join('');
}

// SECURITY: keeps a user id out of storage keys.
function fingerprint(value: string): string {
  let hash = 0xCBF29CE484222325n;
  for (const char of value) {
    hash = BigInt.asUintN(64, (hash ^ BigInt(char.codePointAt(0)!)) * 0x100000001B3n);
  }
  return hash.toString(36);
}

function interruptsOf(value: unknown): Interrupt[] {
  return (Array.isArray(value) ? value : []).map(raw => ({
    id: String(raw?.id ?? ''),
    message: String(raw?.message ?? ''),
    expiresAt: String(raw?.expiresAt ?? ''),
  }));
}

const isNotFound = (error: unknown): boolean => error instanceof ApiError && error.status === 404;

export function createChat(options: ChatOptions) {
  const { getToken, now = Date.now } = options;
  let { locale } = options;
  const sleep = options.sleep ?? ((ms: number) => new Promise<void>(resolve => setTimeout(resolve, ms)));
  const api: Api = createApi(options.baseUrl, options.widget, options.fetch ?? ((...args) => fetch(...args)));
  const store = createStore(options.widget, options.storage);
  const session = createSession({ api, store, getToken, actor: options.actor, ticket: options.ticket, lapsed: options.lapsed });
  const events = options.events ?? (typeof window === 'undefined' ? undefined : window);

  const view = reactive<{ phase: Phase }>({ phase: 'loading' });
  const state = reactive<ChatState>({
    get status(): ChatStatus {
      if (view.phase === 'ready') {
        return state.items.length ? 'idle' : 'greeting';
      }
      if (view.phase === 'streaming') {
        return state.items.some(item => item.kind === 'tool' && item.state === 'running') ? 'tool' : 'streaming';
      }
      return view.phase;
    },
    offline: globalThis.navigator?.onLine === false,
    items: [],
    approvals: [],
    canRetry: false,
    retryAt: undefined,
    hasPrevious: false,
    config: undefined,
    identity: undefined,
    unknown: false,
    left: 0,
  });

  let generation = 0;
  let busy = false;
  let opened = false;
  let destroyed = false;
  let aborter = new AbortController();
  let chats: Chats | undefined;
  let runId: string | undefined;
  let stopRequested = false;
  let retryAction: ((mine: number) => Promise<void>) | undefined;
  let posting: AbortController | undefined;
  let returned: string | undefined;
  // NOTE: the last text the server refused, for a new page to hold.
  let unsent = '';
  let told = false;
  let decision: { of: string, key: string } | undefined;
  let active = false;
  const emit = options.emit ?? (() => {});

  async function ensureSession(): Promise<void> {
    await session.ensure();
    state.identity = session.claims()?.identity;
    state.unknown = false;
    if (!active) {
      active = true;
      emit('session', { active });
    }
  }

  function endSession(): void {
    session.forget();
    if (active) {
      active = false;
      emit('session', { active });
    }
  }

  function setPhase(next: Phase, retry?: (mine: number) => Promise<void>): void {
    view.phase = next;
    retryAction = retry;
    state.canRetry = !!retry;
    if (next !== 'approval') {
      state.approvals = [];
    }
  }

  const scope = (): string => {
    if (getToken) {
      return session.claims()?.identity ?? '';
    }
    return options.actor ? `anon-${fingerprint(options.actor)}` : 'anon';
  };

  function keep(next: Chats): void {
    chats = next;
    state.hasPrevious = !!next.previous;
    store.setChats(scope(), next);
  }

  function blank(): void {
    state.items = [];
    state.retryAt = undefined;
    runId = undefined;
    decision = undefined;
    stopRequested = false;
    unsent = '';
  }

  function reset(): void {
    generation++;
    busy = false;
    opened = false;
    aborter.abort();
    chats = undefined;
    state.hasPrevious = false;
    blank();
  }

  /** One action at a time; a later reset makes whatever it was doing stale. */
  async function exclusive(action: (mine: number) => Promise<void>): Promise<void> {
    if (busy || destroyed) {
      return;
    }
    busy = true;
    aborter = new AbortController();
    const mine = generation;
    try {
      await action(mine);
    } catch (error) {
      await fail(error, mine);
    } finally {
      if (mine === generation) {
        busy = false;
      }
    }
  }

  /** True when the config, read past the cache, says the widget is off. */
  async function switchedOff(): Promise<boolean> {
    try {
      return !(await api.config(true)).enabled;
    } catch (error) {
      return isNotFound(error);
    }
  }

  function refusedSite(): void {
    // NOTE: an iframe page is let in by its ticket, so its own origin is not what was refused.
    if (!told && !options.ticket && globalThis.location) {
      told = true;
      console.error(`oagent widget: the server refused this site. Add ${location.origin} to the widget’s allowed sites.`);
    }
  }

  // SECURITY: off the screen and out of memory until the server names the visitor again.
  function forgetScreen(): void {
    chats = undefined;
    opened = false;
    state.unknown = true;
    state.hasPrevious = false;
    blank();
  }

  async function fail(error: unknown, mine: number, retry?: (mine: number) => Promise<void>): Promise<void> {
    if (mine !== generation || error instanceof StaleError) {
      return;
    }
    const gone = error instanceof ApiError && error.code === 'WGT002';
    if (gone || error instanceof SignInError) {
      // SECURITY: before the config read, which may hang; the page may no longer be that visitor's.
      if (error instanceof SignInError) {
        forgetScreen();
      }
      const off = await switchedOff();
      if (mine !== generation) {
        return;
      }
      if (off) {
        setPhase('unavailable');
        return;
      }
      if (gone) {
        refusedSite();
      }
    }
    if (error instanceof SignInError || error instanceof UnknownVisitorError) {
      // SECURITY: who is at the page is in doubt.
      forgetScreen();
      if (error instanceof SignInError) {
        setPhase('signin');
      } else {
        setPhase('failed', begin);
      }
    } else if (error instanceof EndedError) {
      if (error.revoked) {
        store.dropChats(scope());
        chats = undefined;
      }
      state.hasPrevious = false;
      setPhase('ended');
    } else if (error instanceof TicketError) {
      options.newTicket?.(unsent);
      setPhase('failed');
    } else if (error instanceof IdentityError) {
      chats = undefined;
      state.hasPrevious = false;
      blank();
      setPhase('loading');
      await open(mine).catch(again => fail(again, mine));
    } else if (error instanceof ApiError && error.code === 'WGT001') {
      state.retryAt = error.retryAfter ? now() + error.retryAfter * 1000 : undefined;
      setPhase('daily_cap');
    } else if (error instanceof RefusedError || gone) {
      setPhase('unavailable');
    } else if (error instanceof ApiError && error.status < 500 && error.status !== 429) {
      setPhase('failed');
    } else {
      if (error instanceof ApiError && error.retryAfter) {
        state.retryAt = now() + error.retryAfter * 1000;
      }
      setPhase('failed', retry);
    }
  }

  async function loadHistory(thread: string, mine: number): Promise<void> {
    const messages: unknown[] = [];
    try {
      for (let after = 0; ;) {
        if (mine !== generation) {
          return;
        }
        const page = await session.call(token => api.messages(token, thread, after));
        const got = page.messages ?? [];
        messages.push(...got.map(entry => entry.message));
        if (got.length < pageSize || !(page.next_after! > after)) {
          break;
        }
        after = page.next_after!;
      }
    } catch (error) {
      if (!isNotFound(error)) {
        throw error;
      }
    }
    if (mine === generation) {
      state.items = historyItems(messages, locale);
    }
  }

  async function readRun(id: string): Promise<RunView | undefined> {
    try {
      return await session.call(token => api.run(token, id));
    } catch (error) {
      if (isNotFound(error)) {
        return undefined;
      }
      throw error;
    }
  }

  function settle(run: RunView | undefined): void {
    const approvals = interruptsOf(run?.interrupts);
    if (run?.status === 'awaiting_approval' && getToken && approvals.length) {
      state.approvals = approvals;
      setPhase('approval');
    } else if (run?.status === 'completed') {
      setPhase('ready');
    } else {
      setPhase(run?.status === 'cancelled' ? 'stopped' : 'failed');
    }
  }

  /** After a lost stream: poll the run until it ends, then take the stored messages. Nothing is sent. */
  async function recover(id: string, mine: number, streamed = false): Promise<void> {
    runId = id;
    setPhase('streaming');
    // NOTE: a stop that had no run to name yet is sent now.
    if (stopRequested) {
      await cancel(id);
      if (mine !== generation) {
        return;
      }
    }
    let run: RunView | undefined;
    for (let poll = 0; poll < maxPolls; poll++) {
      let wait = Math.min(1000 * 2 ** poll, maxWait);
      try {
        run = await readRun(id);
        if (run?.status !== 'running') {
          break;
        }
      } catch (error) {
        if (error instanceof ApiError && (error.status === 429 || error.status >= 500)) {
          wait = error.retryAfter ? error.retryAfter * 1000 : wait;
        } else if (!(error instanceof TypeError || error instanceof SyntaxError)) {
          throw error;
        }
      }
      await sleep(Math.min(Math.max(wait, 1000), 60_000));
      if (mine !== generation) {
        return;
      }
    }
    // NOTE: a stopped reply is not stored, so history would take what was streamed off the screen.
    if (!streamed || run?.status !== 'cancelled') {
      try {
        await loadHistory(chats!.current.thread, mine);
      } catch (error) {
        if (!(error instanceof TypeError || error instanceof SyntaxError || error instanceof ApiError)) {
          throw error;
        }
      }
    }
    if (mine === generation) {
      settle(run);
    }
  }

  async function cancel(id: string): Promise<void> {
    const reading = aborter;
    try {
      await session.call(token => api.cancel(token, id));
      stopRequested = false;
      // NOTE: a stream gone quiet would never report the cancel, so ask the run instead.
      reading.abort();
    } catch (error) {
      // NOTE: otherwise the turn goes on and the stream still reports how it ends.
      if (error instanceof IdentityError) {
        reset();
        await exclusive(begin);
      } else if (error instanceof SignInError || error instanceof UnknownVisitorError || error instanceof EndedError) {
        // NOTE: the turn is over for this page, so its stream may not settle the screen again.
        generation++;
        busy = false;
        stopRequested = false;
        aborter.abort();
        await fail(error, generation, begin);
      }
    }
  }

  /** Reads one turn's stream; true once it said how the turn ended. */
  async function follow(response: Response, request: Request, mine: number, signal: AbortSignal): Promise<boolean> {
    let toolRan = false;
    try {
      for await (const event of readEvents(watched(response.body!, signal, maxSilence))) {
        if (mine !== generation) {
          return true;
        }
        if (event.type === 'RUN_STARTED' && typeof event.runId === 'string') {
          runId = event.runId;
          keep({ ...chats!, current: { ...chats!.current, run: runId } });
          if (stopRequested) {
            await cancel(runId);
          }
        } else if (event.type === 'RUN_FINISHED') {
          finished(event);
          return true;
        } else if (event.type === 'RUN_ERROR') {
          if (event.code === 'detached' || event.code === 'interrupted' || (event.code === 'awaiting_approval' && getToken)) {
            return false;
          }
          if (event.code === 'cancelled') {
            setPhase('stopped');
          } else {
            const safe = !toolRan && event.code !== 'awaiting_approval' && request.body.messages.length > 0;
            setPhase('failed', safe ? again => resend(request.body.messages[0]!.content, again) : undefined);
          }
          return true;
        } else {
          toolRan ||= event.type === 'TOOL_CALL_START';
          applyEvent(state.items, event, locale);
          const tool = state.items.find(item => item.kind === 'tool' && item.id === event.toolCallId);
          if (tool?.kind === 'tool' && (event.type === 'TOOL_CALL_START' || event.type === 'TOOL_CALL_RESULT')) {
            emit('tool', { id: tool.id, state: tool.state });
          }
        }
      }
    } catch (error) {
      if (!(error instanceof TypeError || (error as Error)?.name === 'AbortError')) {
        throw error;
      }
    }
    return false;
  }

  function finished(event: AgUiEvent): void {
    const outcome = event.outcome as { type?: unknown, interrupts?: unknown } | undefined;
    if (outcome?.type === 'interrupt') {
      settle({ status: 'awaiting_approval', interrupts: outcome.interrupts });
    } else {
      setPhase('ready');
    }
    replied();
  }

  function replied(): void {
    const asked = state.items.findLastIndex(item => item.kind === 'message' && item.role === 'user');
    for (const item of state.items.slice(asked + 1)) {
      if (item.kind === 'message') {
        emit('message', { id: item.id, role: item.role, text: item.text });
      }
    }
  }

  const unnamed = (error: unknown): boolean => error instanceof SignInError || error instanceof UnknownVisitorError;

  // NOTE: a POST that gets no headers would stream forever, so it is given up on like a silent stream.
  async function answered(token: string, request: Request, reading: AbortController): Promise<Response> {
    const timer = setTimeout(() => reading.abort(), maxSilence);
    posting = reading;
    try {
      return await api.postRun(token, request.body, request.key, reading.signal);
    } finally {
      clearTimeout(timer);
      posting = undefined;
    }
  }

  async function again(request: Request, mine: number): Promise<void> {
    if (!await post(request, mine)) {
      returned = request.body.messages[0]?.content;
    }
  }

  function unsay(id: string | undefined): void {
    state.items = state.items.filter(item => item.kind !== 'message' || item.id !== id);
  }

  /** False when the server refused the turn without storing it. */
  async function post(request: Request, mine: number): Promise<boolean> {
    setPhase('streaming');
    state.retryAt = undefined;
    runId = undefined;
    const decides = !!request.body.resume;
    const sentId = request.body.messages[0]?.id;
    const reading = aborter;
    const { signal } = reading;
    let response: Response;
    try {
      response = await session.call(token => answered(token, request, reading));
    } catch (error) {
      if (mine !== generation) {
        return true;
      }
      if (unnamed(error)) {
        await fail(error, mine);
        if (view.phase === 'unavailable') {
          unsay(sentId);
        }
        return false;
      }
      let stored = !(error instanceof ApiError && error.code === 'APR001');
      if (error instanceof EndedError || error instanceof TicketError) {
        unsent = request.body.messages[0]?.content ?? '';
      }
      const last = chats?.current.run;
      if (error instanceof ApiError && error.run) {
        await recover(error.run, mine);
        // NOTE: the thread's run was another turn's, so this text may never have been stored.
        stored &&= !sentId || mine !== generation || state.items.some(item => item.id === sentId);
      } else if (last && ((error instanceof ApiError && error.code.startsWith('APR')) || (decides && (error instanceof TypeError || signal.aborted)))) {
        await recover(last, mine);
      } else {
        await fail(error, mine, next => again(request, next));
        stored &&= view.phase !== 'unavailable';
      }
      if (!stored) {
        unsay(sentId);
      }
      return stored;
    }
    if (await follow(response, request, mine, signal) || mine !== generation) {
      return true;
    }
    if (runId) {
      await recover(runId, mine, true);
    } else {
      setPhase('failed', next => again(request, next));
    }
    return true;
  }

  async function submit(text: string, id: string, mine: number): Promise<boolean> {
    try {
      setPhase('streaming');
      await ensureSession();
      if (mine !== generation) {
        return true;
      }
      if (!chats) {
        keep({ ...session.claims()!, current: { thread: `w-${randomId()}` } });
      }
    } catch (error) {
      if (error instanceof TicketError) {
        unsent = text;
        await fail(error, mine);
        return false;
      }
      await fail(error, mine, async (next) => {
        if (!await submit(text, id, next)) {
          returned = text;
        }
      });
      if (view.phase === 'unavailable') {
        unsay(id);
        return false;
      }
      return !unnamed(error);
    }
    const body: RunBody = { threadId: chats!.current.thread, messages: [{ id, role: 'user', content: text }] };
    return post({ key: randomId(), body }, mine);
  }

  /** A turn that failed after it was stored is sent again as a new message, only when the visitor asks. */
  async function resend(text: string, mine: number): Promise<void> {
    const id = `m-${randomId()}`;
    const last = state.items.findLast(item => item.kind === 'message' && item.role === 'user');
    const at = last ? state.items.indexOf(last) : state.items.length;
    state.items.splice(at, state.items.length - at, { kind: 'message', id, role: 'user', text });
    if (!await submit(text, id, mine)) {
      returned = text;
    }
  }

  const waiting = (): boolean => !!state.retryAt && state.retryAt > now();
  const canSend = (): boolean => !busy && !destroyed && opened && !state.offline && !waiting()
    && (['ready', 'failed', 'stopped', 'daily_cap'].includes(view.phase));

  async function open(mine: number): Promise<void> {
    if (getToken) {
      await ensureSession();
    }
    chats = store.chats(scope());
    if (chats && !getToken) {
      await ensureSession();
    }
    if (mine !== generation) {
      return;
    }
    if (chats && !getToken && chats.epoch !== session.claims()!.epoch) {
      setPhase('ended');
      return;
    }
    // NOTE: the same epoch under another identity is another visitor, whose chats these are not.
    if (chats && !getToken && chats.identity !== session.claims()!.identity) {
      chats = undefined;
    }
    opened = true;
    state.hasPrevious = !!chats?.previous;
    await resume(mine);
  }

  async function resume(mine: number): Promise<void> {
    if (chats) {
      await loadHistory(chats.current.thread, mine);
    }
    const last = chats?.current.run;
    const run = last && mine === generation ? await readRun(last) : undefined;
    if (mine !== generation) {
      return;
    }
    if (run?.status === 'running') {
      await recover(last!, mine);
    } else if (run?.status === 'awaiting_approval') {
      settle(run);
    } else {
      setPhase('ready');
    }
  }

  async function begin(mine: number): Promise<void> {
    setPhase('loading');
    try {
      const config = await api.config();
      if (mine !== generation) {
        return;
      }
      state.config = sanitizeConfig(config.config ?? {});
      if (config.enabled) {
        emit('ready', {});
      }
      if (!config.enabled) {
        setPhase('unavailable');
      } else if (!getToken && !config.anonymous) {
        setPhase('signin');
      } else {
        await open(mine);
      }
    } catch (error) {
      if (isNotFound(error) && view.phase === 'loading' && !state.config) {
        setPhase('unavailable');
      } else {
        await fail(error, mine, begin);
      }
    }
  }

  /** False when nothing was stored, so the page should keep the text. */
  async function send(text: string): Promise<boolean> {
    const content = text.trim();
    if (!content || !canSend()) {
      return false;
    }
    let accepted = true;
    await exclusive(async (mine) => {
      const id = `m-${randomId()}`;
      state.items.push({ kind: 'message', id, role: 'user', text: content });
      stopRequested = false;
      emit('message', { id, role: 'user', text: content });
      accepted = await submit(content, id, mine);
    });
    return accepted;
  }

  function decide(approved: boolean): Promise<void> {
    if (view.phase !== 'approval' || state.offline || !chats) {
      return Promise.resolve();
    }
    const thread = chats.current.thread;
    return exclusive(async (mine) => {
      const resume = state.approvals.map(({ id }) => ({ interruptId: id, status: 'resolved' as const, payload: { approved } }));
      const of = JSON.stringify(resume);
      decision = decision?.of === of ? decision : { of, key: randomId() };
      stopRequested = false;
      await post({ key: decision.key, body: { threadId: thread, messages: [], resume } }, mine);
    });
  }

  function newChat(): void {
    if (busy || view.phase === 'unavailable' || (view.phase !== 'ended' && !state.items.length)) {
      return;
    }
    // NOTE: ended sessions took the ticket with them.
    if (view.phase === 'ended' && options.ticket && options.newTicket?.(unsent, true)) {
      store.dropChats(scope());
      return;
    }
    const previous = view.phase === 'ended' ? undefined : chats?.current;
    blank();
    // NOTE: only an epoch the server gave is saved; with none, the first turn starts the thread.
    const claims = session.claims();
    if (claims) {
      keep({ ...claims, current: { thread: `w-${randomId()}` }, previous });
    } else {
      chats = undefined;
      state.hasPrevious = false;
    }
    opened = true;
    setPhase('ready');
  }

  function previousChat(): Promise<void> {
    if (busy || !state.hasPrevious) {
      return Promise.resolve();
    }
    return exclusive(async (mine) => {
      const { current, previous } = chats!;
      blank();
      keep({ ...chats!, current: previous!, previous: current });
      setPhase('loading');
      await resume(mine);
    });
  }

  /** Resolves once an anonymous chat has started over. */
  function forgetHere(): Promise<void> {
    reset();
    endSession();
    state.identity = undefined;
    state.unknown = false;
    state.left++;
    if (view.phase === 'unavailable') {
      return Promise.resolve();
    }
    if (getToken) {
      setPhase('signin');
      return Promise.resolve();
    }
    return exclusive(begin);
  }

  // NOTE: sessionStorage.clear() names no key either, and is no logout.
  function isSessionStorage(area: Storage | null): boolean {
    try {
      return !!area && area === globalThis.sessionStorage;
    } catch {
      return false;
    }
  }

  /** Ends the visitor on this device first, then tells the server; false when the server did not confirm. */
  async function logout(): Promise<boolean> {
    const token = session.token();
    const secret = store.secret();
    const restarted = forgetHere();
    store.clear();
    let confirmed = true;
    if (token || secret) {
      confirmed = await api.logout(token, secret).then(() => true, () => false);
    }
    await restarted;
    return confirmed;
  }

  const listeners: Record<string, (event: Event) => void> = {
    online: () => {
      state.offline = false;
    },
    offline: () => {
      state.offline = true;
    },
    storage: (event) => {
      const { key, newValue, storageArea } = event as StorageEvent;
      if (key ? newValue === null && store.owns(key) : key === null && !isSessionStorage(storageArea)) {
        void forgetHere();
      }
    },
  };
  for (const [name, listener] of Object.entries(listeners)) {
    events?.addEventListener(name, listener);
  }

  return {
    state: readonly(state),
    start: () => exclusive(begin),
    send,
    /** The language of tool states received from now on. */
    setLocale(next: string): void {
      locale = next;
    },
    /** Resolves to a text the server did not keep, for the page to hold. */
    async retry(): Promise<string | undefined> {
      if (!retryAction || waiting() || state.offline) {
        return undefined;
      }
      stopRequested = false;
      returned = undefined;
      await exclusive(retryAction);
      return returned;
    },
    async stop(): Promise<void> {
      if (view.phase !== 'streaming') {
        return;
      }
      stopRequested = true;
      if (runId) {
        await cancel(runId);
        return;
      }
      // NOTE: the server may hold the turn already, and only the headers lead to the run id that cancels it.
      const reading = posting;
      setTimeout(() => {
        if (reading && posting === reading) {
          reading.abort();
        }
      }, stopWait);
    },
    approve: () => decide(true),
    decline: () => decide(false),
    newChat,
    previousChat,
    logout,
    destroy(): void {
      destroyed = true;
      reset();
      session.forget();
      for (const [name, listener] of Object.entries(listeners)) {
        events?.removeEventListener(name, listener);
      }
    },
  };
}

export type Chat = ReturnType<typeof createChat>;
