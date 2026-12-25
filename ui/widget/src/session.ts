import type { Api, SessionGrant, Who } from './api';
import type { Store } from './storage';

import { ApiError } from './api';
import { within } from './stream';

export class SignInError extends Error {}
/** The visitor's chats ended: a new epoch, or with revoked a logout made elsewhere. */
export class EndedError extends Error {
  constructor(readonly revoked = false) {
    super('widget chat ended');
  }
}
/** A new token now names another visitor, so nothing of the last one may be sent. */
export class IdentityError extends Error {}
export class RefusedError extends Error {}
export class StaleError extends Error {}
/** The server no longer takes this page's ticket, so only a new page can sign in. */
export class TicketError extends Error {}
export class UnknownVisitorError extends Error {}

/** The server's word on a session: its epoch, and an opaque digest that names the visitor. */
export interface Claims { epoch: number; identity: string; }

export interface SessionOptions {
  api: Api;
  store: Store;
  getToken?: () => Promise<string>;
  actor?: string;
  ticket?: string;
  /** True once the ticket is too old to send. */
  lapsed?: () => boolean;
}

const tokenPattern = /^wst_\S+$/;
const identityPattern = /^[\w-]{1,128}$/;

function claimsOf({ epoch, identity }: Who): Claims {
  if (!Number.isInteger(epoch) || typeof identity !== 'string' || !identityPattern.test(identity)) {
    throw new Error('widget session answer lacks epoch or identity');
  }
  return { epoch: epoch as number, identity };
}

const refused = (error: unknown): boolean => error instanceof ApiError && error.status === 401;

/** Holds the session token in memory and repeats a refused call after exactly one refresh. */
export function createSession({ api, store, getToken, actor, ticket, lapsed }: SessionOptions) {
  let token: string | undefined;
  let last: Claims | undefined;
  let pending: Promise<string> | undefined;
  let generation = 0;

  async function fromHost(): Promise<string> {
    let got: unknown;
    try {
      got = await within(getToken!());
    } catch {
      // SECURITY: the host's error may carry its own secrets, so it goes no further.
    }
    if (typeof got !== 'string' || !tokenPattern.test(got)) {
      throw new SignInError();
    }
    return got;
  }

  async function whoIs(): Promise<{ next: string, who: Who }> {
    for (let attempt = 0; ; attempt++) {
      const next = await fromHost();
      try {
        return { next, who: await within(api.whoami(next)) };
      } catch (error) {
        if (!refused(error)) {
          // SECURITY: whose token this is stays unknown, so the last visitor's chat must not stay up.
          throw last ? new UnknownVisitorError() : error;
        }
        if (attempt) {
          throw new SignInError();
        }
      }
    }
  }

  async function exchange(started: number): Promise<SessionGrant> {
    // SECURITY: the server refuses a lapsed ticket like a revoked secret, which would drop the visitor's.
    if (ticket && lapsed?.()) {
      throw new RefusedError();
    }
    const secret = store.secret();
    let grant: SessionGrant;
    try {
      grant = await within(api.session({ visitor: secret, actor, ticket }));
    } catch (error) {
      if (secret && refused(error) && started === generation) {
        store.dropSecret();
        last = undefined;
        throw new EndedError(true);
      }
      if (ticket && !secret && refused(error)) {
        throw new TicketError();
      }
      throw error;
    }
    if (started !== generation) {
      throw new StaleError();
    }
    // NOTE: without Web Locks another tab may have made the visitor meanwhile; use that one.
    if (!secret && store.secret()) {
      return exchange(started);
    }
    claimsOf(grant);
    if (typeof grant.visitor === 'string') {
      store.setSecret(grant.visitor);
    }
    return grant;
  }

  async function locked(started: number): Promise<SessionGrant> {
    const locks = globalThis.navigator?.locks;
    if (!locks) {
      return exchange(started);
    }
    let ran = false;
    try {
      return await locks.request(store.lock, () => {
        ran = true;
        return exchange(started);
      });
    } catch (error) {
      // NOTE: with site data blocked the lock itself is refused.
      if (ran) {
        throw error;
      }
      return exchange(started);
    }
  }

  async function mint(): Promise<string> {
    const started = generation;
    let next: string;
    let who: Who;
    if (getToken) {
      ({ next, who } = await whoIs());
    } else {
      who = await locked(started);
      next = String((who as SessionGrant).token);
    }
    if (started !== generation) {
      throw new StaleError();
    }
    const claims = claimsOf(who);
    const before = last;
    token = next;
    last = claims;
    if (before && before.identity !== claims.identity) {
      throw new IdentityError();
    }
    if (before && !getToken && before.epoch !== claims.epoch) {
      throw new EndedError();
    }
    return next;
  }

  function ensure(): Promise<string> {
    if (token) {
      return Promise.resolve(token);
    }
    if (!pending) {
      const mine: Promise<string> = mint().finally(() => {
        if (pending === mine) {
          pending = undefined;
        }
      });
      pending = mine;
    }
    return pending;
  }

  return {
    ensure,
    token: (): string | undefined => token,
    claims: (): Claims | undefined => last,
    async call<T>(request: (token: string) => Promise<T>): Promise<T> {
      const started = generation;
      const used = await ensure();
      const identity = last?.identity;
      // SECURITY: a request belongs to the visitor who made it, and to no one after a logout.
      const sameVisitor = (): void => {
        if (started !== generation) {
          throw new StaleError();
        }
        if (last?.identity !== identity) {
          throw new IdentityError();
        }
      };
      sameVisitor();
      try {
        return await request(used);
      } catch (error) {
        if (!refused(error)) {
          throw error;
        }
      }
      sameVisitor();
      if (token === used) {
        token = undefined;
      }
      const next = await ensure();
      sameVisitor();
      try {
        return await request(next);
      } catch (error) {
        if (!refused(error)) {
          throw error;
        }
        token = undefined;
        throw getToken ? new SignInError() : new RefusedError();
      }
    },
    forget(): void {
      generation++;
      token = undefined;
      last = undefined;
      pending = undefined;
    },
  };
}
