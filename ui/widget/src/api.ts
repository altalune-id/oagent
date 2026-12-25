import { safeUrl } from './links';

export interface WidgetConfig { enabled: boolean; anonymous?: boolean; signed?: boolean; config?: Record<string, unknown>; }
export interface Interrupt { id: string; message: string; expiresAt: string; }
export interface RunView { status: string; interrupts?: unknown; }
export interface HistoryPage { messages?: { message?: unknown }[]; next_after?: number; }
export interface Who { epoch?: unknown; identity?: unknown; }
export interface SessionGrant extends Who { token?: unknown; visitor?: unknown; }
export interface RunBody {
  threadId: string;
  messages: { id: string, role: 'user', content: string }[];
  resume?: { interruptId: string, status: 'resolved', payload: { approved: boolean } }[];
}

/** A refusal from the server; it carries no credential. */
export class ApiError extends Error {
  constructor(
    readonly status: number,
    readonly code: string,
    readonly retryAfter?: number,
    readonly run?: string,
  ) {
    super(`widget request refused: ${status} ${code}`);
  }
}

interface Init { token?: string; body?: unknown; headers?: Record<string, string>; keepalive?: boolean; signal?: AbortSignal; cache?: RequestCache; }

const links = ['privacy_url', 'contact_url', 'sign_in_url', 'logo_url'];
export const pageSize = 200;

export function sanitizeConfig(config: Record<string, unknown>): Record<string, unknown> {
  const out = { ...config };
  for (const name of links) {
    const href = safeUrl(out[name]);
    if (href) {
      out[name] = href;
    } else {
      delete out[name];
    }
  }
  return out;
}

export function createApi(baseUrl: string, widget: string, fetcher: typeof fetch) {
  let origin = baseUrl;
  while (origin.endsWith('/')) {
    origin = origin.slice(0, -1);
  }
  const base = `${origin}/api/v1/widget/${encodeURIComponent(widget)}`;

  async function request(method: string, path: string, init: Init = {}): Promise<Response> {
    const headers: Record<string, string> = { ...init.headers };
    if (init.token) {
      headers.Authorization = `Bearer ${init.token}`;
    }
    if (init.body !== undefined) {
      headers['Content-Type'] = 'application/json';
    }
    const response = await fetcher(`${base}${path}`, {
      method,
      headers,
      body: init.body === undefined ? undefined : JSON.stringify(init.body),
      credentials: 'omit',
      keepalive: init.keepalive,
      signal: init.signal,
      cache: init.cache,
    });
    if (response.ok) {
      return response;
    }
    const body = await response.json().catch(() => undefined) as { code?: unknown, meta?: { run?: unknown } } | undefined;
    const after = Number(response.headers.get('Retry-After'));
    throw new ApiError(
      response.status,
      typeof body?.code === 'string' ? body.code : '',
      after > 0 ? after : undefined,
      typeof body?.meta?.run === 'string' ? body.meta.run : undefined,
    );
  }

  const read = async <T>(method: string, path: string, init?: Init): Promise<T> => await (await request(method, path, init)).json() as T;

  return {
    /** With fresh, past the browser's cache. */
    config: (fresh?: boolean) => read<WidgetConfig>('GET', '/config', { cache: fresh ? 'no-store' : undefined }),
    session: (body: { visitor?: string, actor?: string, ticket?: string }) => read<SessionGrant>('POST', '/sessions', { body }),
    whoami: (token: string) => read<Who>('GET', '/session', { token }),
    async logout(token: string | undefined, visitor: string | undefined): Promise<void> {
      await request('POST', '/logout', { token, body: { visitor }, keepalive: true });
    },
    postRun: (token: string, body: RunBody, key: string, signal: AbortSignal) =>
      request('POST', '/runs', { token, body, headers: { 'Idempotency-Key': key }, signal }),
    run: (token: string, run: string) => read<RunView>('GET', `/runs/${encodeURIComponent(run)}`, { token }),
    async cancel(token: string, run: string): Promise<void> {
      await request('POST', `/runs/${encodeURIComponent(run)}/cancel`, { token });
    },
    messages: (token: string, thread: string, after: number) =>
      read<HistoryPage>('GET', `/threads/${encodeURIComponent(thread)}/messages?after=${after}&limit=${pageSize}`, { token }),
  };
}

export type Api = ReturnType<typeof createApi>;
