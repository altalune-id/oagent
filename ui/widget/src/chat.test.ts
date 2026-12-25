import type { Chat, ChatOptions } from './chat';

import { describe, expect, it, vi } from 'vitest';
import { createChat } from './chat';
import { fakeServer, finished, hanging, interrupted, json, memoryStorage, offlineError, refusal, reply, sse, started, token } from './testing/server';

type Server = ReturnType<typeof fakeServer>;

function make(server: Server, options: Partial<ChatOptions> = {}) {
  const storage = options.storage ?? memoryStorage();
  const sleeps: number[] = [];
  const chat = createChat({
    widget: 'wg1',
    baseUrl: 'https://api.example/',
    fetch: server.fetch,
    storage,
    sleep: async (ms) => {
      sleeps.push(ms);
    },
    ...options,
  });
  return { chat, storage, sleeps };
}

async function ready(server: Server, options: Partial<ChatOptions> = {}) {
  const made = make(server, options);
  await made.chat.start();
  return made;
}

const texts = (chat: Chat) => chat.state.items.map(item => item.text);
const signed = (user = 'user-1') => vi.fn(async () => token({ a: user }));
const dump = (storage: Storage) => Array.from({ length: storage.length }, (_, i) => `${storage.key(i)}=${storage.getItem(storage.key(i)!)}`).join('\n');

describe('start', () => {
  it('greets a new anonymous visitor without minting a session', async () => {
    const server = fakeServer();
    const { chat } = await ready(server);
    expect(chat.state.status).toBe('greeting');
    expect(server.to('POST sessions')).toHaveLength(0);
    expect(server.calls[0]!.path).toBe('https://api.example/api/v1/widget/wg1/config');
  });

  it('keeps only safe links of the config', async () => {
    const { chat } = await ready(fakeServer());
    expect(chat.state.config).toEqual({ privacy_url: 'https://a.example/p' });
  });

  it('is unavailable for a switched-off or unknown widget', async () => {
    for (const answer of [() => json({ enabled: false }), () => refusal(404, 'WGT002')]) {
      const server = fakeServer();
      server.on('GET config', answer);
      const { chat } = await ready(server);
      expect(chat.state.status).toBe('unavailable');
      await chat.send('hi');
      expect(server.to('POST runs')).toHaveLength(0);
    }
  });

  it('can be started again after a network failure', async () => {
    const server = fakeServer();
    server.on('GET config', offlineError);
    const { chat } = await ready(server);
    expect(chat.state.status).toBe('failed');
    expect(chat.state.canRetry).toBe(true);
    await chat.retry();
    expect(chat.state.status).toBe('greeting');
  });

  it('runs one start at a time', async () => {
    const server = fakeServer();
    const { chat } = make(server);
    await Promise.all([chat.start(), chat.start()]);
    expect(server.to('GET config')).toHaveLength(1);
  });

  it('asks for sign-in when anonymous chats are off and the page gives no token', async () => {
    const server = fakeServer();
    server.on('GET config', () => json({ enabled: true, signed: true, config: {} }));
    const { chat } = await ready(server);
    expect(chat.state.status).toBe('signin');
  });

  it('restores a returning visitor with the stored secret', async () => {
    const server = fakeServer();
    const first = await ready(server);
    await first.chat.send('hi');
    server.on('GET messages', () => json({
      messages: [
        { seq: 1, message: { id: 'm1', role: 'user', content: 'hi' } },
        { seq: 2, message: { id: 'v_b', role: 'assistant', toolCalls: [{ id: 'v_c', function: { name: '' } }] } },
        { seq: 3, message: { id: 'v_d', role: 'tool', toolCallId: 'v_c', content: '{"state":"failed","label":""}' } },
        { seq: 4, message: { id: 'v_e', role: 'assistant', content: 'Sorry' } },
        { seq: 5, message: { id: 'v_f', role: 'system', content: 'no' } },
      ],
      next_after: 5,
    }));
    const { chat } = await ready(server, { storage: first.storage });
    expect(server.to('POST sessions')[1]!.body).toEqual({ visitor: 'wvs_secret' });
    expect(texts(chat)).toEqual(['hi', 'That didn’t work', 'Sorry']);
    expect(chat.state.status).toBe('idle');
  });

  it('pages through a long history', async () => {
    const server = fakeServer();
    const first = await ready(server);
    await first.chat.send('hi');
    const page = (from: number, count: number) => () => json({
      messages: Array.from({ length: count }, (_, i) => ({ seq: from + i, message: { id: `m${from + i}`, role: 'user', content: 'x' } })),
      next_after: from + count - 1,
    });
    server.on('GET messages', page(1, 200), page(201, 3));
    const { chat } = await ready(server, { storage: first.storage });
    expect(chat.state.items).toHaveLength(203);
    expect(server.to('GET messages')[1]!.path).toContain('after=200');
  });
});

describe('send', () => {
  it('streams a reply and remembers the chat', async () => {
    const server = fakeServer();
    const { chat, storage } = await ready(server);
    await chat.send('  hi  ');
    expect(texts(chat)).toEqual(['hi', 'Hello']);
    expect(chat.state.status).toBe('idle');
    const [run] = server.to('POST runs');
    expect(run!.headers.Authorization).toMatch(/^Bearer wst_/);
    expect(run!.headers['Idempotency-Key']).toBeTruthy();
    expect(run!.body.threadId).toMatch(/^[\w.:@-]{1,128}$/);
    expect(run!.body.messages).toEqual([{ id: expect.any(String), role: 'user', content: 'hi' }]);
    expect(dump(storage)).toContain('wvs_secret');
    expect(dump(storage)).not.toContain('wst_');
    expect(dump(storage)).not.toContain('hi');
  });

  it('ignores blank text', async () => {
    const server = fakeServer();
    const { chat } = await ready(server);
    await chat.send('   ');
    expect(server.to('POST runs')).toHaveLength(0);
  });

  it('never sends twice for two quick calls', async () => {
    const server = fakeServer();
    const { chat } = await ready(server);
    await Promise.all([chat.send('one'), chat.send('one'), chat.retry(), chat.approve()]);
    expect(server.to('POST runs')).toHaveLength(1);
    expect(server.to('POST sessions')).toHaveLength(1);
  });

  it('shows tool states with its own words when a label is empty, and ignores unknown events', async () => {
    const server = fakeServer();
    const seen: string[] = [];
    let chat!: Chat;
    server.on('POST runs', () => sse([
      started,
      { type: 'SOMETHING_NEW', delta: 'x' },
      { type: 'TOOL_CALL_START', toolCallId: 'a', toolCallName: '' },
      { type: 'TOOL_CALL_START', toolCallId: 'b', toolCallName: 'Looking up your order' },
      { type: 'TOOL_CALL_END', toolCallId: 'a' },
      { type: 'TEXT_MESSAGE_CONTENT', messageId: 'none', delta: 7 },
      { type: 'TOOL_CALL_RESULT', toolCallId: 'a', content: '{"state":"done","label":""}' },
      { type: 'TOOL_CALL_RESULT', toolCallId: 'b', content: '{"state":"done","label":"Looked up your order"}' },
      { type: 'TOOL_CALL_START', toolCallId: 'c' },
      { type: 'TOOL_CALL_RESULT', toolCallId: 'c', content: 'not json' },
      { type: 'TOOL_CALL_RESULT', toolCallId: 'zz', content: '{}' },
      finished,
    ]));
    server.on('POST runs', () => sse([started, { type: 'TOOL_CALL_START', toolCallId: 'd', toolCallName: '' }], true));
    server.always('GET run', () => {
      seen.push(chat.state.status, ...texts(chat).slice(-1) as string[]);
      return json({ status: 'completed' });
    });
    ({ chat } = await ready(server, { locale: 'id-ID' }));
    await chat.send('hi');
    expect(texts(chat)).toEqual(['hi', 'Selesai', 'Looked up your order', 'Tidak berhasil']);
    await chat.send('again');
    expect(seen).toEqual(['tool', 'Sedang diproses']);
  });

  it('refreshes exactly once on 401 and repeats with the same key', async () => {
    const server = fakeServer();
    server.on('POST runs', () => refusal(401, 'GEN002'));
    const { chat } = await ready(server);
    await chat.send('hi');
    const runs = server.to('POST runs');
    expect(runs).toHaveLength(2);
    expect(runs[1]!.headers['Idempotency-Key']).toBe(runs[0]!.headers['Idempotency-Key']);
    expect(runs[1]!.body).toEqual(runs[0]!.body);
    expect(runs[1]!.headers.Authorization).not.toBe(runs[0]!.headers.Authorization);
    expect(server.to('POST sessions')).toHaveLength(2);
    expect(texts(chat)).toEqual(['hi', 'Hello']);
  });

  it('gives up after the second 401', async () => {
    const server = fakeServer();
    server.always('POST runs', () => refusal(401, 'GEN002'));
    const { chat } = await ready(server);
    await chat.send('hi');
    expect(server.to('POST runs')).toHaveLength(2);
    expect(server.to('POST sessions')).toHaveLength(2);
    expect(chat.state.status).toBe('unavailable');
  });

  it.each([
    ['a failed stream with no tool', [started, { type: 'RUN_ERROR', message: 'x' }], true],
    ['a failed stream after a tool', [started, { type: 'TOOL_CALL_START', toolCallId: 'a' }, { type: 'RUN_ERROR' }], false],
  ])('offers to try again only when safe: %s', async (_, events, canRetry) => {
    const server = fakeServer();
    server.on('POST runs', () => sse(events as object[]));
    const { chat } = await ready(server);
    await chat.send('hi');
    expect(chat.state.status).toBe('failed');
    expect(chat.state.canRetry).toBe(canRetry);
    await chat.retry();
    const runs = server.to('POST runs');
    expect(runs).toHaveLength(canRetry ? 2 : 1);
    if (canRetry) {
      expect(runs[1]!.headers['Idempotency-Key']).not.toBe(runs[0]!.headers['Idempotency-Key']);
      expect(texts(chat)).toEqual(['hi', 'Hello']);
    }
  });

  it('retries a request that never got an answer with the same key and body, only when asked', async () => {
    const server = fakeServer();
    server.on('POST runs', offlineError);
    const { chat, sleeps } = await ready(server);
    await chat.send('hi');
    expect(chat.state.status).toBe('failed');
    expect(server.to('POST runs')).toHaveLength(1);
    expect(sleeps).toEqual([]);
    await chat.retry();
    const runs = server.to('POST runs');
    expect(runs[1]!.headers['Idempotency-Key']).toBe(runs[0]!.headers['Idempotency-Key']);
    expect(runs[1]!.body).toEqual(runs[0]!.body);
    expect(texts(chat)).toEqual(['hi', 'Hello']);
  });

  it('honors Retry-After and the daily cap', async () => {
    let now = 1000;
    for (const [code, status] of [['RUN002', 'failed'], ['WGT001', 'daily_cap']] as const) {
      const server = fakeServer();
      server.on('POST runs', () => refusal(429, code, { retryAfter: 30 }));
      const { chat } = await ready(server, { now: () => now });
      await chat.send('hi');
      expect(chat.state.status).toBe(status);
      expect(chat.state.retryAt).toBe(now + 30_000);
      await chat.retry();
      await chat.send('more');
      expect(server.to('POST runs')).toHaveLength(1);
      now += 30_000;
      await (status === 'failed' ? chat.retry() : chat.send('more'));
      expect(server.to('POST runs')).toHaveLength(2);
      expect(chat.state.status).toBe('idle');
    }
  });

  it('shows no retry for a refused request', async () => {
    const server = fakeServer();
    server.on('POST runs', () => refusal(400, 'GEN004'));
    const { chat } = await ready(server);
    await chat.send('hi');
    expect(chat.state.status).toBe('failed');
    expect(chat.state.canRetry).toBe(false);
  });

  it('keeps an offline visitor’s message unsent', async () => {
    const server = fakeServer();
    const events = new EventTarget();
    const { chat } = await ready(server, { events });
    events.dispatchEvent(new Event('offline'));
    expect(chat.state.offline).toBe(true);
    await chat.send('hi');
    expect(server.to('POST runs')).toHaveLength(0);
    events.dispatchEvent(new Event('online'));
    expect(chat.state.offline).toBe(false);
  });
});

describe('a refused send', () => {
  it('is reported when the text was not stored, so the page can keep it', async () => {
    const server = fakeServer();
    server.on('POST runs', () => refusal(409, 'APR001'));
    const { chat } = await ready(server);
    expect(await chat.send('keep me')).toBe(false);
    expect(chat.state.items).toEqual([]);
    expect(await chat.send('now')).toBe(true);
  });

  it('is reported when nothing was tried', async () => {
    const { chat } = await ready(fakeServer());
    expect(await chat.send('  ')).toBe(false);
  });
});

describe('recovery', () => {
  const history = () => json({
    messages: [{ seq: 1, message: { id: 'm1', role: 'user', content: 'hi' } }, { seq: 2, message: { id: 'v_a', role: 'assistant', content: 'All of it' } }],
    next_after: 2,
  });

  it.each([
    ['a dropped stream', () => sse([started, ...reply('All')], true)],
    ['a stream that just ends', () => sse([started])],
    ['a detached stream', () => sse([started, { type: 'RUN_ERROR', code: 'detached' }])],
  ])('polls the run then reloads after %s, sending nothing again', async (_, answer) => {
    const server = fakeServer();
    server.on('POST runs', answer);
    server.on('GET run', () => json({ status: 'running' }), () => refusal(429, 'RUN002', { retryAfter: 7 }), offlineError);
    server.on('GET messages', history);
    const { chat, sleeps } = await ready(server);
    await chat.send('hi');
    expect(server.to('GET run')).toHaveLength(4);
    expect(sleeps[1]).toBe(7000);
    expect(server.to('POST runs')).toHaveLength(1);
    expect(texts(chat)).toEqual(['hi', 'All of it']);
    expect(chat.state.status).toBe('idle');
  });

  it.each([
    ['failed', 'failed'],
    ['cancelled', 'stopped'],
    ['interrupted', 'failed'],
  ])('maps a %s run to %s', async (status, expected) => {
    const server = fakeServer();
    server.on('POST runs', () => sse([started], true));
    server.on('GET run', () => json({ status }));
    const { chat } = await ready(server);
    await chat.send('hi');
    expect(chat.state.status).toBe(expected);
    expect(chat.state.canRetry).toBe(false);
  });

  it('gives up polling a run that never ends', async () => {
    const server = fakeServer();
    server.on('POST runs', () => sse([started], true));
    server.always('GET run', () => json({ status: 'running' }));
    const { chat } = await ready(server);
    await chat.send('hi');
    expect(chat.state.status).toBe('failed');
    expect(server.to('GET run').length).toBeLessThan(100);
  });

  it('follows the run named by a request already in progress', async () => {
    const server = fakeServer();
    server.on('POST runs', () => refusal(409, 'RUN007', { meta: { run: 'run9' } }));
    server.on('GET messages', history);
    const { chat } = await ready(server);
    await chat.send('hi');
    expect(server.to('GET run')[0]!.path).toMatch(/\/runs\/run9$/);
    expect(texts(chat)).toEqual(['hi', 'All of it']);
  });

  it('resumes a running turn after a reload', async () => {
    const server = fakeServer();
    const first = await ready(server);
    await first.chat.send('hi');
    server.always('GET messages', history);
    server.on('GET run', () => json({ status: 'running' }));
    const { chat } = await ready(server, { storage: first.storage });
    expect(chat.state.status).toBe('idle');
    expect(texts(chat)).toEqual(['hi', 'All of it']);
    expect(server.to('GET run')).toHaveLength(2);
    expect(server.to('POST runs')).toHaveLength(1);
  });
});

describe('stop', () => {
  it('cancels the running turn, even before its id is known', async () => {
    const server = fakeServer();
    server.on('POST runs', () => sse([started, { type: 'RUN_ERROR', code: 'cancelled' }]));
    const { chat } = await ready(server);
    const sending = chat.send('hi');
    await chat.stop();
    await sending;
    expect(server.to('POST cancel')).toHaveLength(1);
    expect(server.to('POST cancel')[0]!.path).toMatch(/\/runs\/run1\/cancel$/);
    expect(chat.state.status).toBe('stopped');
  });

  it('does nothing when no turn runs', async () => {
    const server = fakeServer();
    const { chat } = await ready(server);
    await chat.stop();
    expect(server.to('POST cancel')).toHaveLength(0);
  });
});

describe('approvals', () => {
  async function waiting(server = fakeServer()) {
    server.on('POST runs', () => sse([started, interrupted]));
    const made = await ready(server, { getToken: signed() });
    await made.chat.send('refund me');
    return { server, ...made };
  }

  it('shows the request and blocks the composer', async () => {
    const { server, chat } = await waiting();
    expect(chat.state.status).toBe('approval');
    expect(chat.state.approvals).toEqual(interrupted.outcome.interrupts);
    await chat.send('hello?');
    expect(server.to('POST runs')).toHaveLength(1);
  });

  it.each([['approve', true], ['decline', false]] as const)('%s answers every request once', async (action, approved) => {
    const { server, chat } = await waiting();
    await Promise.all([chat[action](), chat.approve(), chat.decline()]);
    const runs = server.to('POST runs');
    expect(runs).toHaveLength(2);
    expect(runs[1]!.body).toEqual({ threadId: runs[0]!.body.threadId, messages: [], resume: [{ interruptId: 'v_i1', status: 'resolved', payload: { approved } }] });
    expect(chat.state.status).toBe('idle');
    expect(chat.state.approvals).toEqual([]);
  });

  it('keeps the request and its key when the answer may not have arrived', async () => {
    const { server, chat } = await waiting();
    const open = () => json({ status: 'awaiting_approval', interrupts: interrupted.outcome.interrupts });
    server.on('POST runs', offlineError);
    server.on('GET run', open);
    await chat.approve();
    expect(chat.state.status).toBe('approval');
    expect(server.to('POST runs')).toHaveLength(2);
    await chat.approve();
    const runs = server.to('POST runs');
    expect(runs[2]!.headers['Idempotency-Key']).toBe(runs[1]!.headers['Idempotency-Key']);
  });

  it('reloads when the request was already decided', async () => {
    const { server, chat } = await waiting();
    server.on('POST runs', () => refusal(409, 'APR003'));
    server.on('GET messages', () => json({ messages: [{ message: { id: 'm', role: 'user', content: 'refund me' } }] }));
    await chat.approve();
    expect(chat.state.status).toBe('idle');
    expect(chat.state.approvals).toEqual([]);
  });

  it('brings the request back after a reload', async () => {
    const { server, storage } = await waiting();
    server.on('GET run', () => json({ status: 'awaiting_approval', interrupts: interrupted.outcome.interrupts }));
    const { chat } = await ready(server, { storage, getToken: signed() });
    expect(chat.state.status).toBe('approval');
    expect(chat.state.approvals).toHaveLength(1);
  });

  it('never offers one to an anonymous visitor', async () => {
    const server = fakeServer();
    server.on('POST runs', () => sse([started, { type: 'RUN_ERROR', code: 'awaiting_approval' }]));
    const { chat } = await ready(server);
    await chat.send('hi');
    expect(chat.state.status).toBe('failed');
    expect(chat.state.canRetry).toBe(false);
    expect(server.to('GET run')).toHaveLength(0);
  });
});

describe('signed visitors', () => {
  it.each([
    ['throws', async () => {
      throw new Error('token wst_leak');
    }],
    ['gives nothing', async () => ''],
    ['gives something else', async () => 'sk_live_1'],
  ])('asks for sign-in and never turns anonymous when getToken %s', async (_, getToken) => {
    const server = fakeServer();
    const { chat } = await ready(server, { getToken });
    expect(chat.state.status).toBe('signin');
    await chat.send('hi');
    expect(server.to('POST sessions')).toHaveLength(0);
    expect(server.to('POST runs')).toHaveLength(0);
    expect(JSON.stringify(chat.state)).not.toContain('wst_');
  });

  it('asks for sign-in when the refresh fails in the middle of a send', async () => {
    const server = fakeServer();
    server.on('POST runs', () => refusal(401, 'GEN002'));
    const getToken = vi.fn(async () => token()).mockResolvedValueOnce(token()).mockRejectedValueOnce(new Error('x'));
    const { chat } = await ready(server, { getToken });
    await chat.send('hi');
    expect(chat.state.status).toBe('signin');
    expect(getToken).toHaveBeenCalledTimes(2);
    expect(server.to('POST sessions')).toHaveLength(0);
    expect(server.to('POST runs')).toHaveLength(1);
  });

  it('keeps each user’s chats apart and sends nothing across a switch of user', async () => {
    const server = fakeServer();
    server.on('POST runs', () => sse([started, ...reply('Hello'), finished]), () => refusal(401, 'GEN002'));
    let user = 'alice';
    const { chat, storage } = await ready(server, { getToken: async () => token({ a: user }) });
    await chat.send('secret of alice');
    user = 'bob';
    await chat.send('second');
    expect(server.to('POST runs')).toHaveLength(2);
    expect(texts(chat)).toEqual([]);
    expect(chat.state.status).toBe('greeting');
    expect(dump(storage)).not.toContain('alice');
    await chat.send('from bob');
    expect(server.to('POST runs')[2]!.body.threadId).not.toBe(server.to('POST runs')[0]!.body.threadId);
  });
});

describe('the session’s epoch and identity', () => {
  it('come from the server, the token being opaque', async () => {
    const server = fakeServer();
    server.on('GET session', () => json({ epoch: 0, identity: 'opaque' }));
    const { chat, storage } = await ready(server, { getToken: async () => 'wst_not.parseable' });
    await chat.send('hi');
    expect(chat.state.status).toBe('idle');
    expect(dump(storage)).toContain('chats:opaque');
  });

  it.each([
    ['anonymous, no epoch', {}, { token: 'wst_a.b', visitor: 'wvs_secret', identity: 'i' }],
    ['anonymous, no identity', {}, { token: 'wst_a.b', visitor: 'wvs_secret', epoch: 0 }],
    ['signed, no identity', { getToken: signed() }, { epoch: 0 }],
  ])('are required: %s', async (_, options, answer) => {
    const server = fakeServer();
    server.always('POST sessions', () => json(answer));
    server.always('GET session', () => json(answer));
    const { chat, storage } = await ready(server, options);
    await chat.send('hi');
    expect(chat.state.status).toBe('failed');
    expect(server.to('POST runs')).toHaveLength(0);
    expect(dump(storage)).toBe('');
  });

  it('leave another visitor’s chat alone under the same epoch', async () => {
    const server = fakeServer();
    const first = await ready(server);
    await first.chat.send('mine');
    const seen = server.to('GET messages').length;
    server.on('POST sessions', () => json({ token: token(), visitor: 'wvs_other', epoch: 0, identity: 'someone-else' }));
    const { chat } = await ready(server, { storage: first.storage });
    expect(chat.state.items).toHaveLength(0);
    expect(server.to('GET messages')).toHaveLength(seen);
  });

  it('asks for sign-in when the server refuses the host’s token', async () => {
    const server = fakeServer();
    server.always('GET session', () => refusal(401, 'GEN002'));
    const { chat } = await ready(server, { getToken: signed() });
    expect(chat.state.status).toBe('signin');
  });
});

describe('ended chats', () => {
  async function returning(answer: () => Response) {
    const server = fakeServer();
    const first = await ready(server);
    await first.chat.send('hi');
    server.on('POST sessions', answer);
    const { chat } = await ready(server, { storage: first.storage });
    return { server, chat, storage: first.storage };
  }

  it.each([
    ['a new epoch', () => json({ token: token({ e: 1 }), visitor: 'wvs_secret', epoch: 1, identity: 'anon-id' })],
    ['a revoked visitor', () => refusal(401, 'GEN002')],
  ])('gives the ended state after %s, and a new chat leaves it', async (_, answer) => {
    const { server, chat } = await returning(answer);
    expect(chat.state.status).toBe('ended');
    await chat.send('more');
    expect(server.to('POST runs')).toHaveLength(1);
    chat.newChat();
    expect(chat.state.status).toBe('greeting');
    expect(chat.state.hasPrevious).toBe(false);
    await chat.send('more');
    expect(chat.state.status).toBe('idle');
  });

  it('keeps the messages readable when the epoch changes mid chat', async () => {
    const server = fakeServer();
    const { chat } = await ready(server);
    await chat.send('hi');
    server.on('POST runs', () => refusal(401, 'GEN002'));
    server.on('POST sessions', () => json({ token: token({ e: 1 }), visitor: 'wvs_secret', epoch: 1, identity: 'anon-id' }));
    await chat.send('again');
    expect(chat.state.status).toBe('ended');
    expect(texts(chat)).toEqual(['hi', 'Hello', 'again']);
    expect(server.to('POST runs')).toHaveLength(2);
  });
});

describe('stale identity', () => {
  it('clears the screen when a stop finds another user', async () => {
    const server = fakeServer();
    server.on('POST runs', () => sse([started, { type: 'RUN_ERROR', code: 'cancelled' }]));
    server.on('POST cancel', () => refusal(401, 'GEN002'));
    let user = 'alice';
    const { chat } = await ready(server, { getToken: async () => token({ a: user }) });
    const sending = chat.send('secret of alice');
    user = 'bob';
    await chat.stop();
    await sending;
    expect(texts(chat)).toEqual([]);
  });

  it('offers no previous chat once the chats ended', async () => {
    const server = fakeServer();
    const { chat } = await ready(server);
    await chat.send('one');
    chat.newChat();
    await chat.send('two');
    server.on('POST runs', () => refusal(401, 'GEN002'));
    server.on('POST sessions', () => json({ token: token({ e: 1 }), visitor: 'wvs_secret', epoch: 1, identity: 'anon-id' }));
    await chat.send('three');
    await chat.previousChat();
    expect(chat.state.status).toBe('ended');
    expect(texts(chat)).toEqual(['two', 'Hello', 'three']);
  });
});

describe('new chat', () => {
  it('keeps one previous chat on the device', async () => {
    const server = fakeServer();
    const { chat } = await ready(server);
    chat.newChat();
    expect(chat.state.hasPrevious).toBe(false);
    await chat.send('first');
    chat.newChat();
    expect(chat.state.status).toBe('greeting');
    expect(chat.state.hasPrevious).toBe(true);
    await chat.send('second');
    const [a, b] = server.to('POST runs').map(call => call.body.threadId);
    expect(b).not.toBe(a);
    server.on('GET messages', () => json({ messages: [{ seq: 1, message: { id: 'm', role: 'user', content: 'first' } }] }));
    await chat.previousChat();
    expect(texts(chat)).toEqual(['first']);
    expect(server.to('GET messages')[0]!.path).toContain(`/threads/${a}/messages`);
    expect(chat.state.hasPrevious).toBe(true);
  });

  it('starts empty when the server no longer has the chat', async () => {
    const server = fakeServer();
    const first = await ready(server);
    await first.chat.send('hi');
    server.on('GET messages', () => refusal(404, 'THR001'));
    server.on('GET run', () => refusal(404, 'RUN001'));
    const { chat } = await ready(server, { storage: first.storage });
    expect(chat.state.status).toBe('greeting');
  });
});

describe('logout', () => {
  it('sends token and secret together and forgets everything', async () => {
    const server = fakeServer();
    const { chat, storage } = await ready(server);
    await chat.send('hi');
    expect(await chat.logout()).toBe(true);
    const [call] = server.to('POST logout');
    expect(call!.headers.Authorization).toMatch(/^Bearer wst_/);
    expect(call!.body).toEqual({ visitor: 'wvs_secret' });
    expect(call!.keepalive).toBe(true);
    expect(dump(storage)).toBe('');
    expect(texts(chat)).toEqual([]);
    expect(chat.state.status).toBe('greeting');
  });

  it('works with a stored secret alone and reports a server that did not answer', async () => {
    const server = fakeServer();
    const first = await ready(server);
    await first.chat.send('hi');
    server.on('POST logout', offlineError);
    const { chat, storage } = make(server, { storage: first.storage });
    expect(await chat.logout()).toBe(false);
    expect(server.to('POST logout')[0]!.headers.Authorization).toBeUndefined();
    expect(dump(storage)).toBe('');
  });

  it('does not call getToken again after a signed visitor leaves', async () => {
    const server = fakeServer();
    const getToken = signed();
    const { chat } = await ready(server, { getToken });
    await chat.send('hi');
    await chat.logout();
    expect(chat.state.status).toBe('signin');
    await chat.send('hi');
    expect(getToken).toHaveBeenCalledTimes(1);
    await chat.start();
    expect(chat.state.status).toBe('greeting');
  });

  it('drops a reply that arrives after it, and stores no secret from a late session', async () => {
    const server = fakeServer();
    let release!: (response: Response) => void;
    server.on('POST sessions', () => new Promise<Response>((resolve) => {
      release = resolve;
    }));
    const { chat, storage } = await ready(server);
    const sending = chat.send('hi');
    await chat.logout();
    release(json({ token: token(), visitor: 'wvs_late', epoch: 0, identity: 'i' }));
    await sending;
    expect(dump(storage)).toBe('');
    expect(server.to('POST runs')).toHaveLength(0);
    expect(texts(chat)).toEqual([]);
  });

  it('follows a logout made in another tab', async () => {
    const server = fakeServer();
    const events = new EventTarget();
    const { chat, storage } = await ready(server, { events });
    await chat.send('hi');
    events.dispatchEvent(Object.assign(new Event('storage'), { key: 'other', newValue: null }));
    expect(texts(chat)).toHaveLength(2);
    const key = storage.key(0)!;
    storage.clear();
    events.dispatchEvent(Object.assign(new Event('storage'), { key, newValue: null }));
    expect(texts(chat)).toEqual([]);
  });

  it('stops listening once destroyed', async () => {
    const events = new EventTarget();
    const { chat } = await ready(fakeServer(), { events });
    chat.destroy();
    events.dispatchEvent(new Event('offline'));
    expect(chat.state.offline).toBe(false);
  });
});

describe('blocked storage', () => {
  const blocked = () => {
    const throws = () => {
      throw new DOMException('denied', 'SecurityError');
    };
    return { getItem: throws, setItem: throws, removeItem: throws } as unknown as Storage;
  };

  it('works for the life of the page', async () => {
    const server = fakeServer();
    const { chat } = await ready(server, { storage: blocked() });
    await chat.send('hi');
    chat.newChat();
    await chat.send('again');
    await chat.previousChat();
    expect(chat.state.status).not.toBe('failed');
    await chat.logout();
    expect(server.to('POST logout')[0]!.body).toEqual({ visitor: 'wvs_secret' });
  });
});

describe('secrets', () => {
  it('puts no token, secret or user id in a URL, the state or a log', async () => {
    const spies = (['log', 'warn', 'error', 'info', 'debug'] as const).map(name => vi.spyOn(console, name));
    const server = fakeServer();
    server.on('POST runs', () => refusal(500, 'GEN900'));
    const { chat } = await ready(server, { getToken: signed('person-42') });
    await chat.send('hi');
    const seen = JSON.stringify(chat.state) + server.calls.map(call => call.path).join();
    expect(seen).not.toMatch(/wst_|wvs_|person-42/);
    for (const spy of spies) {
      expect(spy).not.toHaveBeenCalled();
      spy.mockRestore();
    }
  });
});

describe('a visitor the server could not name', () => {
  async function lost() {
    const server = fakeServer();
    const made = await ready(server, { getToken: signed() });
    await made.chat.send('first');
    server.on('POST runs', () => refusal(401, 'GEN002'));
    server.on('GET session', () => refusal(500, 'GEN900'));
    const before = dump(made.storage);
    const accepted = await made.chat.send('second');
    return { server, before, accepted, ...made };
  }

  it('keeps the text and the stored chat, and sends no new thread', async () => {
    const { server, chat, storage, before, accepted } = await lost();
    expect(accepted).toBe(false);
    expect(chat.state.unknown).toBe(true);
    expect(chat.state.items).toEqual([]);
    expect(await chat.send('typed meanwhile')).toBe(false);
    expect(dump(storage)).toBe(before);
    expect(server.to('POST runs')).toHaveLength(2);
  });

  it('keeps the text when the name was lost during a stop', async () => {
    const server = fakeServer();
    server.on('POST runs', () => sse([started, { type: 'RUN_ERROR', code: 'cancelled' }]));
    server.on('POST cancel', () => refusal(401, 'GEN002'));
    const { chat } = await ready(server, { getToken: signed() });
    server.on('GET session', () => refusal(500, 'GEN900'), () => refusal(500, 'GEN900'));
    const sending = chat.send('hi');
    await chat.stop();
    await sending;
    expect(await chat.send('typed')).toBe(false);
  });

  it('reloads the same chat from the server on Try again', async () => {
    const { server, chat } = await lost();
    const thread = server.to('POST runs')[0]!.body.threadId;
    server.on('GET messages', () => json({ messages: [{ message: { id: 'm1', role: 'user', content: 'first' } }], next_after: 0 }));
    await chat.retry();
    expect(chat.state.unknown).toBe(false);
    expect(texts(chat)).toEqual(['first']);
    expect(server.to('GET messages').at(-1)!.path).toContain(`/threads/${thread}/`);
  });
});

describe('a POST that gets no answer', () => {
  const hang = (call: { signal?: AbortSignal | null }) => new Promise<Response>((_, reject) => {
    call.signal!.addEventListener('abort', () => reject(new DOMException('aborted', 'AbortError')));
  });

  it.each(['the wait', 'Stop'])('is given up on by %s, and retried only when asked, with the same key', async (by) => {
    vi.useFakeTimers();
    const server = fakeServer();
    server.on('POST runs', hang);
    const { chat } = await ready(server);
    const sending = chat.send('hi');
    await vi.advanceTimersByTimeAsync(10);
    if (by === 'Stop') {
      await chat.stop();
      await vi.advanceTimersByTimeAsync(4000);
      expect(chat.state.status).toBe('streaming');
      await vi.advanceTimersByTimeAsync(1500);
    } else {
      await vi.advanceTimersByTimeAsync(45_000);
    }
    await sending;
    vi.useRealTimers();
    expect(chat.state.status).toBe('failed');
    expect(chat.state.canRetry).toBe(true);
    // NOTE: no headers, so no run to name; sending again could start a turn the server never had.
    expect(server.to('POST runs')).toHaveLength(1);
    await chat.retry();
    const [first, again] = server.to('POST runs');
    expect(again!.headers['Idempotency-Key']).toBe(first!.headers['Idempotency-Key']);
    expect(chat.state.status).toBe('idle');
  });
});

describe('try again that meets another tab’s run', () => {
  it('gives the text back', async () => {
    const server = fakeServer();
    server.on('POST runs', offlineError);
    server.on('POST runs', () => refusal(409, 'THR003', { meta: { run: 'run9' } }));
    const { chat } = await ready(server);
    await chat.send('mine');
    expect(await chat.retry()).toBe('mine');
    expect(texts(chat)).not.toContain('mine');
  });
});

describe('stop before the headers arrive', () => {
  it('lets them arrive, and then cancels the run once', async () => {
    vi.useFakeTimers();
    const server = fakeServer();
    server.on('POST runs', () => new Promise<Response>((resolve) => {
      setTimeout(() => resolve(sse([started, { type: 'RUN_ERROR', code: 'cancelled' }])), 1000);
    }));
    const { chat } = await ready(server);
    const sending = chat.send('hi');
    await vi.advanceTimersByTimeAsync(10);
    await chat.stop();
    await vi.advanceTimersByTimeAsync(10_000);
    await sending;
    vi.useRealTimers();
    expect(server.to('POST cancel')).toHaveLength(1);
    expect(server.to('POST runs')[0]!.signal).toBeDefined();
    expect(chat.state.status).toBe('stopped');
  });
});

describe('a refresh that never answers', () => {
  const never = () => new Promise<never>(() => {});

  it.each([
    ['POST sessions', {}, 'failed'],
    ['GET session', { getToken: signed() }, 'failed'],
  ])('is given up on: %s', async (route, options, status) => {
    vi.useFakeTimers();
    const server = fakeServer();
    const { chat } = await ready(server, options);
    await chat.send('first');
    server.on('POST runs', () => refusal(401, 'GEN002'));
    server.on(route, never);
    const sending = chat.send('second');
    await vi.advanceTimersByTimeAsync(45_000);
    await sending;
    vi.useRealTimers();
    expect(chat.state.status).toBe(status);
  });

  it('is given up on: the host’s getToken', async () => {
    vi.useFakeTimers();
    const server = fakeServer();
    const getToken = signed();
    const { chat } = await ready(server, { getToken });
    await chat.send('first');
    server.on('POST runs', () => refusal(401, 'GEN002'));
    getToken.mockImplementation(never);
    const sending = chat.send('second');
    await vi.advanceTimersByTimeAsync(45_000);
    await sending;
    vi.useRealTimers();
    expect(chat.state.status).toBe('signin');
  });
});

function silent(call: { signal?: AbortSignal | null }): Promise<Response> {
  return new Promise((_, reject) => {
    call.signal!.addEventListener('abort', () => reject(new DOMException('aborted', 'AbortError')));
  });
}

describe('stop on an approved action that gets no answer', () => {
  it('cancels the run it was approving, once, and sends nothing again', async () => {
    vi.useFakeTimers();
    const server = fakeServer();
    server.on('POST runs', () => sse([started, interrupted]), silent);
    server.always('GET run', () => json({ id: 'run1', status: 'running' }));
    server.on('POST cancel', () => {
      server.always('GET run', () => json({ id: 'run1', status: 'cancelled' }));
      return json({}, 202);
    });
    const { chat } = await ready(server, { getToken: signed(), sleep: undefined });
    await chat.send('refund');
    const approving = chat.approve();
    await vi.advanceTimersByTimeAsync(10);
    await chat.stop();
    await vi.advanceTimersByTimeAsync(20_000);
    await approving;
    expect(server.to('POST cancel')).toHaveLength(1);
    expect(server.to('POST runs')).toHaveLength(2);
    expect(chat.state.status).toBe('stopped');
  });
});

describe('a server that numbers each turn’s messages from one', () => {
  it('keeps the two replies apart', async () => {
    const server = fakeServer();
    server.on('POST runs', () => sse([started, ...reply('First'), finished]), () => sse([started, ...reply('Second'), finished]));
    const { chat } = await ready(server);
    await chat.send('one');
    await chat.send('two');
    expect(texts(chat)).toEqual(['one', 'First', 'two', 'Second']);
  });

  it('keeps the words before an approval when the resumed turn reuses the id', async () => {
    const server = fakeServer();
    server.on('POST runs', () => sse([started, ...reply('May I?'), interrupted]), () => sse([started, ...reply('Done'), finished]));
    const { chat } = await ready(server, { getToken: signed() });
    await chat.send('refund');
    await chat.approve();
    expect(texts(chat)).toEqual(['refund', 'May I?', 'Done']);
  });
});

describe('a ticket the server no longer takes', () => {
  const lost = () => refusal(401, 'GEN002');

  async function ended(newTicket: (draft: string) => boolean) {
    const server = fakeServer();
    const made = await ready(server, { ticket: 'wet_old', newTicket });
    await made.chat.send('one');
    server.always('POST sessions', lost);
    server.on('POST runs', lost);
    await made.chat.send('two');
    expect(made.chat.state.status).toBe('ended');
    return made;
  }

  it('asks for a new page on Start a new chat, keeping the refused text', async () => {
    const newTicket = vi.fn(() => true);
    const { chat, storage } = await ended(newTicket);
    expect(newTicket).not.toHaveBeenCalled();
    chat.newChat();
    expect(newTicket).toHaveBeenCalledExactlyOnceWith('two', true);
    expect(dump(storage)).not.toContain('thread');
  });

  it('starts over in place when the page will not reload again', async () => {
    const { chat } = await ended(() => false);
    chat.newChat();
    expect(chat.state.status).toBe('greeting');
  });

  it.each([true, false])('asks for a new page when a first session is refused (reload: %s)', async (reloads) => {
    const server = fakeServer();
    server.always('POST sessions', lost);
    const newTicket = vi.fn(() => reloads);
    const { chat } = await ready(server, { ticket: 'wet_old', newTicket });
    await expect(chat.send('hi')).resolves.toBe(false);
    expect(newTicket).toHaveBeenCalledExactlyOnceWith('hi');
    expect(chat.state.status).toBe('failed');
  });

  it('asks for nothing without a ticket', async () => {
    const server = fakeServer();
    server.always('POST sessions', lost);
    const newTicket = vi.fn(() => true);
    const { chat } = await ready(server, { newTicket });
    await chat.send('hi');
    expect(newTicket).not.toHaveBeenCalled();
  });
});

describe('stop in the middle of a reply', () => {
  it('keeps what was streamed, though the server stored none of it', async () => {
    const server = fakeServer();
    server.on('POST runs', () => hanging([started, ...reply('Half a sen').slice(0, 2)]));
    const { chat } = await ready(server, { sleep: undefined });
    const sending = chat.send('hi');
    await vi.waitFor(() => expect(texts(chat)).toEqual(['hi', 'Half a sen']));
    await chat.stop();
    await sending;
    expect(chat.state.status).toBe('stopped');
    expect(texts(chat)).toEqual(['hi', 'Half a sen']);
  });
});

describe('a widget switched off mid-chat', () => {
  it('keeps an anonymous chat and gives the text back', async () => {
    const server = fakeServer();
    const { chat } = await ready(server);
    await chat.send('one');
    server.off();
    await expect(chat.send('two')).resolves.toBe(false);
    expect(chat.state.status).toBe('unavailable');
    expect(texts(chat)).toEqual(['one', 'Hello']);
    expect(server.to('GET config').at(-1)!.cache).toBe('no-store');
    await chat.send('three');
    expect(texts(chat)).toEqual(['one', 'Hello']);
  });

  it('asks for sign-in only when the config, read again, says the widget is on', async () => {
    const server = fakeServer();
    const { chat } = await ready(server, { getToken: signed() });
    server.always('POST runs', () => refusal(401, 'GEN002'));
    await chat.send('one');
    expect(chat.state.status).toBe('signin');
    expect(server.to('GET config').at(-1)!.cache).toBe('no-store');
  });

  it.each([
    ['mints no token', true],
    ['mints one the server refuses', false],
  ])('leaves nothing of a signed chat when the site %s', async (_, fails) => {
    const server = fakeServer();
    const getToken = signed();
    const { chat } = await ready(server, { getToken });
    await chat.send('one');
    server.off();
    if (fails) {
      getToken.mockRejectedValue(new Error('signed out'));
    }
    await expect(chat.send('two')).resolves.toBe(false);
    expect(chat.state.status).toBe('unavailable');
    expect(chat.state.items).toEqual([]);
    expect(chat.state.hasPrevious).toBe(false);
    expect(chat.state.unknown).toBe(true);
  });
});

describe('a site that is not allowed', () => {
  it('is told the origin to add, once', async () => {
    const log = vi.spyOn(console, 'error').mockImplementation(() => {});
    vi.stubGlobal('location', { origin: 'https://other.example' });
    const server = fakeServer();
    server.always('POST sessions', () => refusal(404, 'WGT002'));
    const { chat } = await ready(server);
    await expect(chat.send('hi')).resolves.toBe(false);
    expect(chat.state.status).toBe('unavailable');
    expect(log).toHaveBeenCalledExactlyOnceWith(expect.stringContaining('Add https://other.example to the widget’s allowed sites'));
    log.mockRestore();
    vi.unstubAllGlobals();
  });
});

describe('a send that meets a run another tab then cancels', () => {
  it('reads the history and gives the text back', async () => {
    const server = fakeServer();
    server.on('POST runs', () => refusal(409, 'THR003', { meta: { run: 'run9' } }));
    server.always('GET run', () => json({ id: 'run9', status: 'cancelled' }));
    const { chat } = await ready(server);
    await expect(chat.send('mine')).resolves.toBe(false);
    expect(server.to('GET messages')).not.toHaveLength(0);
    expect(texts(chat)).toEqual([]);
  });
});

describe('a token that cannot be had during Stop', () => {
  it('takes the chat off the screen and asks to sign in', async () => {
    const server = fakeServer();
    server.on('POST runs', () => hanging([started, ...reply('Half a sen').slice(0, 2)]));
    server.on('POST cancel', () => refusal(401, 'AUT001'));
    const getToken = signed();
    const { chat } = await ready(server, { getToken });
    const sent = chat.send('mine');
    await vi.waitFor(() => expect(chat.state.items).toHaveLength(2));
    getToken.mockRejectedValue(new Error('signed out'));
    await chat.stop();
    await sent;
    await vi.waitFor(() => expect(chat.state.status).toBe('signin'));
    expect(chat.state.items).toEqual([]);
  });
});

describe('a config read that hangs after a token failure', () => {
  it('has already cleared the screen', async () => {
    const server = fakeServer();
    const getToken = signed();
    const { chat } = await ready(server, { getToken });
    await chat.send('secret');
    server.always('GET config', () => new Promise<Response>(() => {}));
    server.on('POST runs', () => refusal(401, 'AUT001'));
    getToken.mockRejectedValue(new Error('signed out'));
    void chat.send('again');
    await vi.waitFor(() => expect(server.to('GET config').length).toBeGreaterThan(1));
    expect(chat.state.items).toEqual([]);
  });
});
