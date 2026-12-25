export interface Call { method: string; path: string; headers: Record<string, string>; body: any; keepalive: boolean; signal?: AbortSignal | null; cache?: string; }
export type Handler = (call: Call) => Response | Promise<Response>;

export function token(claims: { e?: number, a?: string, n?: number } = {}): string {
  const payload = btoa(JSON.stringify({ t: 'session', e: claims.e ?? 0, a: claims.a ?? 'user-1', n: claims.n ?? 0 }))
    .replace(/\+/g, '-')
    .replace(/\//g, '_')
    .replace(/=+$/, '');
  return `wst_${payload}.sig`;
}

export function json(body: unknown, status = 200, headers: Record<string, string> = {}): Response {
  return new Response(JSON.stringify(body), { status, headers: { 'Content-Type': 'application/json', ...headers } });
}

export function refusal(status: number, code: string, extra: { retryAfter?: number, meta?: Record<string, string> } = {}): Response {
  const headers: Record<string, string> = extra.retryAfter ? { 'Retry-After': String(extra.retryAfter) } : {};
  return json({ code, message: 'no', meta: extra.meta }, status, headers);
}

/** An SSE body; with drop the stream errors after the events, as a lost connection does. */
export function sse(events: object[], drop = false): Response {
  const encoder = new TextEncoder();
  const frames = events.map(event => `data: ${JSON.stringify(event)}\n\n`);
  return new Response(new ReadableStream({
    pull(controller) {
      const frame = frames.shift();
      if (frame !== undefined) {
        controller.enqueue(encoder.encode(frame));
      } else if (drop) {
        controller.error(new TypeError('network'));
      } else {
        controller.close();
      }
    },
  }), { headers: { 'Content-Type': 'text/event-stream' } });
}

export const started = { type: 'RUN_STARTED', runId: 'run1' };
export const finished = { type: 'RUN_FINISHED', runId: 'run1' };
/** By default every turn's reply has the same id, as an older runtime numbered them. */
export function reply(text: string, messageId = 'v_a'): object[] {
  return [
    { type: 'TEXT_MESSAGE_START', messageId, role: 'assistant' },
    { type: 'TEXT_MESSAGE_CONTENT', messageId, delta: text },
    { type: 'TEXT_MESSAGE_END', messageId },
  ];
}

/** A reply that says this much and then nothing, until the reader gives up. */
export function hanging(events: object[]): Response {
  const encoder = new TextEncoder();
  return new Response(new ReadableStream({
    start(controller) {
      events.forEach(event => controller.enqueue(encoder.encode(`data: ${JSON.stringify(event)}\n\n`)));
    },
  }), { headers: { 'Content-Type': 'text/event-stream' } });
}
export const interrupted = {
  ...finished,
  outcome: { type: 'interrupt', interrupts: [{ id: 'v_i1', message: 'refund\namount: 5', expiresAt: new Date(Date.now() + 86_400_000).toISOString() }] },
};

export function fakeServer() {
  const calls: Call[] = [];
  const queues = new Map<string, Handler[]>();
  let minted = 0;
  const users = new Map<string, number>();
  const who = (call: Call): { epoch: number, identity: string } => {
    const claims = JSON.parse(atob(call.headers.Authorization!.slice(11).split('.')[0]!.replace(/-/g, '+').replace(/_/g, '/'))) as { e: number, a: string };
    users.set(claims.a, users.get(claims.a) ?? users.size);
    return { epoch: claims.e, identity: `id-${users.get(claims.a)}` };
  };
  // NOTE: like the server, history holds what was asked and every finished reply, never a partial one.
  const history: { message: object }[] = [];
  let status = 'completed';
  const defaults: Record<string, Handler> = {
    'GET config': () => json({ enabled: true, anonymous: true, signed: true, config: { privacy_url: 'https://a.example/p', sign_in_url: 'javascript:alert(1)' } }),
    'POST sessions': () => json({ token: token({ a: 'anon', n: ++minted }), expires_in: 900, visitor: 'wvs_secret', epoch: 0, identity: 'anon-id' }),
    'GET session': call => json(who(call)),
    'POST logout': () => new Response(null, { status: 204 }),
    'POST runs': (call) => {
      history.push(...(call.body.messages as object[]).map(message => ({ message })));
      history.push({ message: { id: `v_${history.length}`, role: 'assistant', content: 'Hello' } });
      status = 'completed';
      return sse([started, ...reply('Hello'), finished]);
    },
    'GET run': () => json({ id: 'run1', status }),
    'POST cancel': () => {
      status = 'cancelled';
      return json({ id: 'run1', status }, 202);
    },
    'GET messages': () => json({ messages: history, next_after: 0 }),
  };
  const route = (method: string, path: string): string => {
    const name = /\/runs\/[^/]+\/cancel$/.test(path)
      ? 'cancel'
      : /\/runs\/[^/]+$/.test(path) ? 'run' : /\/messages/.test(path) ? 'messages' : path.split('/').pop()!;
    return `${method} ${name}`;
  };
  const name = (call: Call): string => route(call.method, call.path);
  return {
    calls,
    /** The widget is switched off: the config says so, sessions are not found and tokens are refused. */
    off() {
      queues.clear();
      defaults['GET config'] = () => json({ enabled: false });
      defaults['POST sessions'] = () => refusal(404, 'WGT002');
      for (const name of ['GET session', 'POST runs', 'GET run', 'POST cancel', 'GET messages']) {
        defaults[name] = () => refusal(401, 'GEN002');
      }
    },
    on(name: string, ...handlers: Handler[]) {
      queues.set(name, [...(queues.get(name) ?? []), ...handlers]);
    },
    always(name: string, handler: Handler) {
      defaults[name] = handler;
    },
    to(name: string): Call[] {
      return calls.filter(call => route(call.method, call.path) === name);
    },
    fetch: (async (url: string, init: RequestInit = {}) => {
      const call: Call = {
        method: init.method ?? 'GET',
        path: url,
        headers: (init.headers ?? {}) as Record<string, string>,
        body: init.body ? JSON.parse(init.body as string) : undefined,
        keepalive: init.keepalive ?? false,
        signal: init.signal,
        cache: init.cache,
      };
      calls.push(call);
      const handler = queues.get(name(call))?.shift() ?? defaults[name(call)]!;
      return handler(call);
    }) as typeof fetch,
  };
}

export function memoryStorage(): Storage {
  const map = new Map<string, string>();
  return {
    get length() {
      return map.size;
    },
    key: index => [...map.keys()][index] ?? null,
    getItem: key => map.get(key) ?? null,
    setItem: (key, value) => void map.set(key, String(value)),
    removeItem: key => void map.delete(key),
    clear: () => map.clear(),
  };
}

export const offlineError: Handler = () => {
  throw new TypeError('Failed to fetch');
};
