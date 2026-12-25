import { describe, expect, it, vi } from 'vitest';
import { ApiError, createApi } from './api';
import { createSession, IdentityError, RefusedError, StaleError } from './session';
import { createStore } from './storage';
import { fakeServer, json, memoryStorage, offlineError, token } from './testing/server';

function make(server: ReturnType<typeof fakeServer>, signed = false) {
  const host = { user: 'alice' };
  const session = createSession({
    api: createApi('https://api.example', 'wg1', server.fetch),
    store: createStore('wg1', memoryStorage()),
    getToken: signed ? async () => token({ a: host.user }) : undefined,
  });
  return { session, host };
}

function gate() {
  let open!: () => void;
  const opened = new Promise<void>((resolve) => {
    open = resolve;
  });
  return { open, opened };
}

async function refused(): Promise<never> {
  throw new ApiError(401, 'GEN002');
}

describe('a refused call', () => {
  it('is stale once the session was forgotten, and is not repeated', async () => {
    const { session } = make(fakeServer(), true);
    let calls = 0;
    const call = session.call(async () => {
      calls++;
      session.forget();
      return refused();
    });
    await expect(call).rejects.toThrow(StaleError);
    expect(calls).toBe(1);
  });

  it('is not repeated when another call’s refresh already named another visitor', async () => {
    const { session, host } = make(fakeServer(), true);
    await session.ensure();
    const second = gate();
    let repeats = 0;
    const slow = session.call(async () => {
      repeats++;
      await second.opened;
      return refused();
    });
    host.user = 'bob';
    await expect(session.call(refused)).rejects.toThrow(IdentityError);
    second.open();
    await expect(slow).rejects.toThrow(IdentityError);
    expect(repeats).toBe(1);
  });

  it('gives no token to an anonymous visitor who became another one', async () => {
    const server = fakeServer();
    const { session } = make(server);
    server.on('POST sessions', () => json({ token: token(), visitor: 'wvs_one', epoch: 0, identity: 'one' }));
    server.on('POST sessions', () => json({ token: token(), visitor: 'wvs_one', epoch: 0, identity: 'one' }));
    server.always('POST sessions', () => json({ token: token(), visitor: 'wvs_two', epoch: 0, identity: 'two' }));
    await expect(session.call(refused)).rejects.toThrow(RefusedError);
    await expect(session.ensure()).rejects.toThrow(IdentityError);
  });
});

describe('site data blocked', () => {
  it('mints without the lock when the browser refuses it, and only then', async () => {
    const server = fakeServer();
    const { session } = make(server);
    vi.stubGlobal('navigator', { locks: { request: async () => {
      throw new DOMException('denied', 'SecurityError');
    } } });
    await session.ensure();
    expect(server.to('POST sessions')).toHaveLength(1);
    vi.unstubAllGlobals();
  });

  it('does not mint twice when the exchange itself failed under the lock', async () => {
    const server = fakeServer();
    server.always('POST sessions', offlineError);
    const { session } = make(server);
    vi.stubGlobal('navigator', { locks: { request: async (_: string, run: () => unknown) => run() } });
    await expect(session.ensure()).rejects.toThrow(TypeError);
    expect(server.to('POST sessions')).toHaveLength(1);
    vi.unstubAllGlobals();
  });
});
