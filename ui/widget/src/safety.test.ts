import type { ChatOptions } from './chat';

import { afterEach, describe, expect, it, vi } from 'vitest';
import { createChat } from './chat';
import { renderMarkdown } from './markdown';
import { fakeServer, finished, json, memoryStorage, offlineError, refusal, reply, sse, started, token } from './testing/server';

type Server = ReturnType<typeof fakeServer>;

function make(server: Server, options: Partial<ChatOptions> = {}) {
  const storage = options.storage ?? memoryStorage();
  const events = new EventTarget();
  const sleeps: number[] = [];
  const chat = createChat({
    widget: 'wg1',
    baseUrl: 'https://api.example',
    fetch: server.fetch,
    storage,
    events,
    sleep: async (ms) => {
      sleeps.push(ms);
    },
    ...options,
  });
  return { chat, storage, events, sleeps };
}

async function ready(server: Server, options: Partial<ChatOptions> = {}) {
  const made = make(server, options);
  await made.chat.start();
  return made;
}

const tick = () => new Promise(resolve => setTimeout(resolve, 0));
async function settle(): Promise<void> {
  for (let i = 0; i < 10; i++) {
    await tick();
  }
}

function deferred<T>() {
  let resolve!: (value: T) => void;
  const promise = new Promise<T>((done) => {
    resolve = done;
  });
  return { promise, resolve };
}

/** A stream the test writes to and ends by hand. */
function live() {
  let controller!: ReadableStreamDefaultController<Uint8Array>;
  const state = { cancelled: false };
  const response = new Response(new ReadableStream<Uint8Array>({
    start(c) {
      controller = c;
    },
    cancel() {
      state.cancelled = true;
    },
  }));
  const send = (...events: object[]) => {
    for (const event of events) {
      controller.enqueue(new TextEncoder().encode(`data: ${JSON.stringify(event)}\n\n`));
    }
  };
  const ping = () => controller.enqueue(new TextEncoder().encode(': ping\n\n'));
  return { response, send, ping, close: () => controller.close(), state };
}

function users() {
  const host = { user: 'alice' as string | undefined };
  const getToken = vi.fn(async () => {
    if (!host.user) {
      throw new Error('signed out');
    }
    return token({ a: host.user });
  });
  return { host, getToken };
}
const sent = (server: Server) => server.to('POST runs').map(call => call.body.messages[0]?.content);
const texts = (items: readonly { text: string }[]) => items.map(item => item.text);
const storageEvent = (events: EventTarget, init: Record<string, unknown>) => events.dispatchEvent(Object.assign(new Event('storage'), init));

afterEach(() => vi.useRealTimers());

describe('a session that changes under a turn', () => {
  it.each(['logout', 'destroy'] as const)('never repeats a refused message after %s', async (end) => {
    const server = fakeServer();
    const { host, getToken } = users();
    const { chat } = await ready(server, { getToken });
    const refused = deferred<Response>();
    server.on('POST runs', () => refused.promise);
    const sending = chat.send('alice private');
    await settle();
    host.user = 'bob';
    const asked = getToken.mock.calls.length;
    await chat[end]();
    refused.resolve(refusal(401, 'GEN002'));
    await sending;
    await settle();
    expect(sent(server)).toEqual(['alice private']);
    expect(getToken.mock.calls.length).toBe(asked);
    expect(chat.state.items).toHaveLength(0);
  });

  it('stores no visitor from a 401 that arrives after logout', async () => {
    const server = fakeServer();
    const { chat, storage } = await ready(server);
    await chat.send('hi');
    const refused = deferred<Response>();
    server.on('POST runs', () => refused.promise);
    const sending = chat.send('again');
    await settle();
    await chat.logout();
    refused.resolve(refusal(401, 'GEN002'));
    await sending;
    await settle();
    expect(server.to('POST sessions')).toHaveLength(1);
    expect(storage.length).toBe(0);
  });

  it('never repeats a request under another identity, whoever refreshed first', async () => {
    const server = fakeServer();
    const { host, getToken } = users();
    const { chat } = await ready(server, { getToken });
    host.user = 'bob';
    server.on('POST runs', () => refusal(401, 'GEN002'));
    await chat.send('alice private');
    await settle();
    expect(sent(server)).toEqual(['alice private']);
    expect(chat.state.items).toHaveLength(0);
  });

  it('never repeats a request when an anonymous refresh names another visitor', async () => {
    const server = fakeServer();
    const { chat } = await ready(server);
    await chat.send('first');
    server.on('POST sessions', () => json({ token: token(), visitor: 'wvs_two', epoch: 0, identity: 'someone-else' }));
    server.on('POST runs', () => refusal(401, 'GEN002'));
    await chat.send('second');
    await settle();
    expect(sent(server)).toEqual(['first', 'second']);
    expect(texts(chat.state.items)).not.toContain('first');
  });

  it('asks for no further history page after destroy', async () => {
    const server = fakeServer();
    const first = await ready(server);
    await first.chat.send('hi');
    const page = deferred<Response>();
    server.on('GET messages', () => page.promise);
    const { chat } = make(server, { storage: first.storage });
    const starting = chat.start();
    await settle();
    const asked = server.to('GET messages').length;
    chat.destroy();
    page.resolve(json({ messages: Array.from({ length: 200 }, (_, i) => ({ message: { id: `m${i}`, role: 'user', content: 'x' } })), next_after: 200 }));
    await starting;
    expect(server.to('GET messages')).toHaveLength(asked);
    expect(chat.state.items).toHaveLength(0);
  });
});

describe('the signed visitor’s session route', () => {
  it('is asked for every new token before a stored chat is read', async () => {
    const server = fakeServer();
    const { getToken } = users();
    const { chat } = await ready(server, { getToken });
    await chat.send('hi');
    server.on('GET messages', () => refusal(401, 'GEN002'));
    const again = make(server, { getToken });
    await again.chat.start();
    const names = server.calls.map(call => call.path.split('/wg1/')[1]!.split('?')[0]);
    expect(names.indexOf('session')).toBeLessThan(names.indexOf('runs'));
    expect(server.to('GET session').length).toBeGreaterThanOrEqual(2);
  });

  it('gets the one refresh on 401', async () => {
    const server = fakeServer();
    const { getToken } = users();
    server.on('GET session', () => refusal(401, 'GEN002'));
    const { chat } = await ready(server, { getToken });
    expect(chat.state.status).toBe('greeting');
    expect(getToken).toHaveBeenCalledTimes(2);
    const refused = fakeServer();
    refused.always('GET session', () => refusal(401, 'GEN002'));
    const second = await ready(refused, { getToken });
    expect(second.chat.state.status).toBe('signin');
    expect(refused.to('GET session')).toHaveLength(2);
  });

  it('keeps nothing on screen while the new token’s visitor is unknown', async () => {
    const server = fakeServer();
    const { host, getToken } = users();
    const { chat } = await ready(server, { getToken });
    await chat.send('alice private');
    host.user = 'bob';
    server.on('POST runs', () => refusal(401, 'GEN002'));
    server.on('GET session', offlineError);
    await chat.send('more');
    expect(chat.state.items).toHaveLength(0);
    expect(chat.state.status).toBe('failed');
    await chat.retry();
    expect(chat.state.items).toHaveLength(0);
    expect(sent(server)).toEqual(['alice private', 'more']);
  });

  it('clears the screen when signing in is needed, and reloads from the server after', async () => {
    const server = fakeServer();
    const { host, getToken } = users();
    const { chat } = await ready(server, { getToken });
    await chat.send('alice private');
    const identity = chat.state.identity;
    host.user = undefined;
    server.on('POST runs', () => refusal(401, 'GEN002'));
    expect(await chat.send('unsent')).toBe(false);
    expect(chat.state.status).toBe('signin');
    expect(chat.state.items).toHaveLength(0);
    expect(chat.state.identity).toBe(identity);
    host.user = 'alice';
    server.on('GET messages', () => json({ messages: [{ message: { id: 'm1', role: 'user', content: 'from server' } }], next_after: 0 }));
    await chat.start();
    expect(texts(chat.state.items)).toEqual(['from server']);
  });

  it('asks for sign-in after a second 401 on a turn', async () => {
    const server = fakeServer();
    const { getToken } = users();
    const { chat } = await ready(server, { getToken });
    server.on('POST runs', () => refusal(401, 'GEN002'), () => refusal(401, 'GEN002'));
    await chat.send('hi');
    expect(chat.state.status).toBe('signin');
    expect(server.to('POST runs')).toHaveLength(2);
  });
});

describe('an unreadable answer after the turn was stored', () => {
  it('is polled again, never sent again', async () => {
    const server = fakeServer();
    const { chat } = await ready(server);
    server.on('POST runs', () => sse([started, { type: 'TOOL_CALL_START', toolCallId: 'a' }], true));
    server.on('GET run', () => new Response('<html>', { status: 200 }));
    await chat.send('hi');
    expect(server.to('GET run').length).toBeGreaterThan(1);
    expect(server.to('POST runs')).toHaveLength(1);
  });

  it('offers no new key when the failure is not a poll’s', async () => {
    const server = fakeServer();
    const { chat } = await ready(server);
    server.on('POST runs', () => sse([started], true));
    server.on('GET run', () => refusal(400, 'GEN001'));
    await chat.send('hi');
    expect(chat.state.status).toBe('failed');
    expect(chat.state.canRetry).toBe(false);
  });
});

describe('a text the server never stored', () => {
  it('comes back when another run is still the thread’s', async () => {
    const server = fakeServer();
    const { chat } = await ready(server);
    server.on('POST runs', offlineError, () => refusal(409, 'RUN007', { meta: { run: 'run1' } }));
    server.on('GET messages', () => json({ messages: [{ message: { id: 'other', role: 'user', content: 'first' } }], next_after: 0 }));
    await chat.send('first');
    expect(await chat.send('second')).toBe(false);
  });
});

describe('a silent stream', () => {
  it('is given up after three pings’ time, pings keeping it alive', async () => {
    const server = fakeServer();
    const { chat } = await ready(server);
    const stream = live();
    server.on('POST runs', () => stream.response);
    server.on('GET messages', () => json({ messages: [{ message: { id: 'm1', role: 'user', content: 'hi' } }] }));
    vi.useFakeTimers();
    const sending = chat.send('hi');
    await vi.advanceTimersByTimeAsync(0);
    stream.send(started);
    await vi.advanceTimersByTimeAsync(40_000);
    stream.ping();
    await vi.advanceTimersByTimeAsync(40_000);
    expect(server.to('GET run')).toHaveLength(0);
    await vi.advanceTimersByTimeAsync(10_000);
    await sending;
    expect(server.to('GET run')).toHaveLength(1);
    expect(stream.state.cancelled).toBe(true);
    expect(chat.state.status).toBe('idle');
  });

  it('is dropped once a cancel is confirmed, and New chat works', async () => {
    const server = fakeServer();
    const { chat } = await ready(server);
    const stream = live();
    server.on('POST runs', () => stream.response);
    server.on('GET run', () => json({ status: 'cancelled' }));
    server.on('GET messages', () => json({ messages: [{ message: { id: 'm1', role: 'user', content: 'hi' } }] }));
    const sending = chat.send('hi');
    await settle();
    stream.send(started);
    await settle();
    await chat.stop();
    await sending;
    expect(chat.state.status).toBe('stopped');
    chat.newChat();
    expect(chat.state.status).toBe('greeting');
  });
});

describe('another tab', () => {
  it('clearing all storage is a logout', async () => {
    const server = fakeServer();
    const { chat, events, storage } = await ready(server);
    await chat.send('hi');
    storage.clear();
    storageEvent(events, { key: null, newValue: null });
    await settle();
    expect(chat.state.items).toHaveLength(0);
  });

  it.each([true, false])('making the visitor at the same time leaves one (web locks: %s)', async (locks) => {
    let queue: Promise<unknown> = Promise.resolve();
    vi.stubGlobal('navigator', {
      onLine: true,
      locks: locks
        ? {
            request: (_: string, work: () => Promise<unknown>) => {
              const next = queue.then(work);
              queue = next.catch(() => {});
              return next;
            },
          }
        : undefined,
    });
    const server = fakeServer();
    let visitors = 0;
    server.always('POST sessions', async (call) => {
      await tick();
      const visitor = (call.body.visitor as string | undefined) ?? `wvs_${++visitors}`;
      return json({ token: token(), visitor, epoch: 0, identity: visitor });
    });
    const storage = memoryStorage();
    const a = await ready(server, { storage });
    const b = await ready(server, { storage });
    await Promise.all([a.chat.send('a'), b.chat.send('b')]);
    vi.unstubAllGlobals();
    expect(a.chat.state.identity).toBe(b.chat.state.identity);
    expect(storage.getItem('oagent:widget:wg1:visitor')).toBe(a.chat.state.identity);
    if (locks) {
      expect(visitors).toBe(1);
    }
  });
});

describe('before the chat is open', () => {
  it('sends nothing, so the stored chat is not overwritten', async () => {
    const server = fakeServer();
    const first = await ready(server);
    await first.chat.send('kept');
    const before = first.storage.getItem('oagent:widget:wg1:chats:anon');
    server.on('GET config', offlineError);
    const { chat } = await ready(server, { storage: first.storage });
    expect(await chat.send('typed early')).toBe(false);
    expect(first.storage.getItem('oagent:widget:wg1:chats:anon')).toBe(before);
    expect(sent(server)).toEqual(['kept']);
  });

  it('saves no epoch the server never gave', async () => {
    const server = fakeServer();
    const { chat, storage } = await ready(server);
    server.on('POST sessions', offlineError);
    await chat.send('hi');
    chat.newChat();
    expect(chat.state.status).toBe('greeting');
    expect(storage.length).toBe(0);
    await chat.send('again');
    expect(chat.state.status).toBe('idle');
  });
});

describe('logout out of turn', () => {
  it('during start still ends on a greeting, or sign-in when signed', async () => {
    for (const [options, status] of [[{}, 'greeting'], [{ getToken: users().getToken }, 'signin']] as const) {
      const server = fakeServer();
      const config = deferred<Response>();
      server.on('GET config', () => config.promise);
      const { chat } = make(server, options);
      void chat.start();
      await chat.logout();
      config.resolve(json({ enabled: true, anonymous: true }));
      await settle();
      expect(chat.state.status).toBe(status);
    }
  });

  it('leaves a switched-off widget unavailable', async () => {
    const server = fakeServer();
    server.on('GET config', () => json({ enabled: false }));
    const { chat } = await ready(server);
    await chat.logout();
    await settle();
    expect(chat.state.status).toBe('unavailable');
  });
});

describe('timers and flags', () => {
  it.each([[0.001, 1000], [999_999_999, 60_000]])('clamps a poll wait of %s s', async (retryAfter, wait) => {
    const server = fakeServer();
    const { chat, sleeps } = await ready(server);
    server.on('POST runs', () => sse([started], true));
    server.on('GET run', () => refusal(429, 'RUN002', { retryAfter }));
    await chat.send('hi');
    expect(sleeps).toEqual([wait]);
  });

  it('forgets an earlier Stop on retry', async () => {
    const server = fakeServer();
    const { chat } = await ready(server);
    const answer = deferred<Response>();
    server.on('POST runs', () => answer.promise);
    const sending = chat.send('hi');
    await settle();
    await chat.stop();
    answer.resolve(refusal(503, 'GEN001'));
    await sending;
    await chat.retry();
    expect(server.to('POST cancel')).toHaveLength(0);
  });

  it('does nothing after destroy', async () => {
    const server = fakeServer();
    const { chat } = await ready(server);
    chat.destroy();
    const calls = server.calls.length;
    expect(await chat.send('hi')).toBe(false);
    await chat.start();
    expect(server.calls).toHaveLength(calls);
  });

  it('trims a long run of brackets after a link in linear time', () => {
    const from = performance.now();
    renderMarkdown(`https://a${')'.repeat(32_000)}a`);
    expect(performance.now() - from).toBeLessThan(250);
  });
});

describe('late events', () => {
  it.each(['logout', 'destroy'] as const)('are ignored after %s, and the request is aborted', async (end) => {
    const server = fakeServer();
    const { chat } = await ready(server);
    const stream = live();
    server.on('POST runs', () => stream.response);
    const sending = chat.send('hi');
    await settle();
    stream.send(started);
    await settle();
    await chat[end]();
    await sending;
    await settle();
    expect(server.to('POST runs')[0]!.signal!.aborted).toBe(true);
    expect(stream.state.cancelled).toBe(true);
    expect(chat.state.items).toHaveLength(0);
    expect(server.to('GET run')).toHaveLength(0);
  });

  it.each(['logout', 'destroy'] as const)('stop a poll after %s', async (end) => {
    const server = fakeServer();
    const wake = deferred<void>();
    const { chat } = await ready(server, { sleep: () => wake.promise });
    server.on('POST runs', () => sse([started], true));
    server.on('GET run', () => json({ status: 'running' }));
    const sending = chat.send('hi');
    await settle();
    await chat[end]();
    wake.resolve();
    await sending;
    expect(server.to('GET run')).toHaveLength(1);
    expect(server.to('GET messages')).toHaveLength(0);
  });

  it('leave a finished poll’s history and state alone after logout', async () => {
    const server = fakeServer();
    const { chat } = await ready(server);
    const page = deferred<Response>();
    server.on('POST runs', () => sse([started], true));
    server.on('GET messages', () => page.promise);
    server.on('GET run', () => json({ status: 'failed' }));
    const sending = chat.send('hi');
    await settle();
    await chat.logout();
    page.resolve(json({ messages: [{ message: { id: 'm1', role: 'user', content: 'old' } }] }));
    await sending;
    await settle();
    expect(chat.state.items).toHaveLength(0);
    expect(chat.state.status).toBe('greeting');
  });

  it('ignore a failure that arrives after logout', async () => {
    const server = fakeServer();
    const { chat } = await ready(server);
    const answer = deferred<Response>();
    server.on('POST runs', () => answer.promise);
    const sending = chat.send('hi');
    await settle();
    await chat.logout();
    answer.resolve(refusal(500, 'GEN001'));
    await sending;
    await settle();
    expect(chat.state.status).toBe('greeting');
    expect(chat.state.canRetry).toBe(false);
  });

  it('are ignored within one chunk, once a listener logs out', async () => {
    const server = fakeServer();
    const made = await ready(server, {
      emit: (name) => {
        if (name === 'tool') {
          void made.chat.logout();
        }
      },
    });
    const events = [started, { type: 'TOOL_CALL_START', toolCallId: 'a' }, ...reply('late'), finished];
    server.on('POST runs', () => new Response(events.map(event => `data: ${JSON.stringify(event)}\n\n`).join('')));
    await made.chat.send('hi');
    await settle();
    expect(made.chat.state.items).toHaveLength(0);
    expect(made.chat.state.status).toBe('greeting');
  });

  it('ignore a session failure that arrives after logout', async () => {
    const server = fakeServer();
    const { chat } = await ready(server);
    const answer = deferred<Response>();
    server.on('POST sessions', () => answer.promise);
    const sending = chat.send('hi');
    await settle();
    await chat.logout();
    answer.resolve(refusal(500, 'GEN001'));
    await sending;
    await settle();
    expect(chat.state.status).toBe('greeting');
  });

  it('keeps a reply that finished before the next turn', async () => {
    const server = fakeServer();
    const { chat } = await ready(server);
    server.on('POST runs', () => sse([started, ...reply('one'), finished]));
    await chat.send('hi');
    expect(texts(chat.state.items)).toEqual(['hi', 'one']);
  });
});
