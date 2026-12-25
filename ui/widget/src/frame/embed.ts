import type { Draft, InitOptions, Widget } from '../sdk';

import { loaderHash, lookKeys, methods, pick, read, version } from './protocol';

export interface EmbedEnv {
  /** The framing window; undefined when the page stands alone. */
  parent?: { postMessage: (data: unknown, targetOrigin: string) => void };
  /** Where messages arrive. */
  events: EventTarget;
  hash: string;
  origin: string;
  init: (options: InitOptions) => Widget & { viewport: (width: number) => void };
  reload: () => void;
  /** Milliseconds since any fixed moment. */
  now: () => number;
  storage?: Storage;
  font?: (family: string) => void;
}

const early = 3600_000;
const retried = 60_000;

/** Runs the chat on the iframe page, on its own or for the loader that framed it. */
export function startEmbed(element: HTMLElement, env: EmbedEnv): void {
  const { widget: id = '', ticket, base = '', origins = '', ttl } = element.dataset;
  // SECURITY: the ticket stays in memory only.
  element.removeAttribute('data-ticket');
  const born = env.now();
  const life = Number(ttl) * 1000 || Infinity;
  const draftKey = `oagent:widget:${id}:draft`;
  let reloading = false;

  function takeDraft(): Draft | undefined {
    try {
      const kept = env.storage?.getItem(draftKey);
      env.storage?.removeItem(draftKey);
      const draft = JSON.parse(kept ?? 'null') as Draft | null;
      return typeof draft?.text === 'string' ? draft : undefined;
    } catch {
      return undefined;
    }
  }

  const reloadKey = `oagent:widget:${id}:reloaded`;

  function reload(draft: Draft): void {
    if (reloading) {
      return;
    }
    reloading = true;
    try {
      if (draft.text) {
        env.storage?.setItem(draftKey, JSON.stringify(draft));
      }
    } catch {
      // NOTE: with storage blocked the draft is lost, not the chat.
    }
    env.reload();
  }

  function takeMark(): boolean {
    try {
      const marked = !!env.storage?.getItem(reloadKey);
      env.storage?.removeItem(reloadKey);
      return marked;
    } catch {
      return false;
    }
  }

  const reloaded = takeMark();

  const renew = {
    draft: takeDraft(),
    /** Reloads for a new ticket when this one is near its end; true once it did. */
    due(draft: Draft): boolean {
      // NOTE: a fresh page is never due, so this cannot loop.
      if (env.now() - born <= life - early) {
        return false;
      }
      reload(draft);
      return true;
    },
    /** Reloads for a refused ticket; a page that such a reload made waits a minute, so it cannot loop. */
    now(draft: Draft, clicked = false): boolean {
      if (reloaded && env.now() - born < retried) {
        return false;
      }
      try {
        env.storage!.setItem(reloadKey, '1');
      } catch {
        // NOTE: with no mark only a click may reload, so a refused page cannot loop.
        if (!clicked) {
          return false;
        }
      }
      reload(draft);
      return true;
    },
    lapsed: (): boolean => env.now() - born >= life,
  };

  const common = { widget: id, baseUrl: `${env.origin}${base}`, ticket, renew };

  if (!env.parent || env.hash !== loaderHash) {
    env.init({ ...common, layout: 'page' });
    return;
  }

  const parent = env.parent;
  const allowed = origins.split(' ').filter(Boolean);
  const asked = new Map<unknown, (token: string) => void>();
  let host: string | undefined;
  let chat: ReturnType<EmbedEnv['init']> | undefined;
  let next = 0;

  const post = (message: Record<string, unknown>): void => parent.postMessage({ oagent: version, ...message }, host!);

  function getToken(): Promise<string> {
    const call = ++next;
    return new Promise((resolve) => {
      asked.set(call, resolve);
      post({ type: 'token-request', id: call });
    });
  }

  function start(message: Record<string, unknown>): void {
    const options = (message.options ?? {}) as Record<string, unknown>;
    if (typeof options.font === 'string') {
      env.font?.(options.font);
    }
    post({ type: 'ready' });
    chat = env.init({
      ...pick(options, lookKeys),
      ...common,
      getToken: options.signed ? getToken : undefined,
      frame: state => post({ type: 'frame', ...state }),
    });
    chat.viewport(Number(message.viewport));
  }

  function call(message: Record<string, unknown>): void {
    const method = methods.find(name => name === message.method);
    const args = Array.isArray(message.args) ? message.args : [];
    if (!chat || !method) {
      return;
    }
    if (method === 'on') {
      const name = args[0] as Parameters<Widget['on']>[0];
      chat.on(name, detail => post({ type: 'event', name, detail }));
    } else if (method === 'logout') {
      void chat.logout().then(value => post({ type: 'result', id: message.id, value }));
    } else if (method === 'setConfig') {
      chat.setConfig(pick(args[0], lookKeys));
    } else {
      chat[method]();
    }
  }

  env.events.addEventListener('message', (event) => {
    const { source, origin, data } = event as MessageEvent;
    // SECURITY: only the framing window counts, on a listed origin, and then only the first one's.
    if (source !== parent || !allowed.includes(origin) || (host && origin !== host)) {
      return;
    }
    const message = read(data);
    if (message?.type === 'init' && !chat) {
      host = origin;
      start(message);
    } else if (!host || !message) {
      return;
    }
    if (message.type === 'viewport') {
      chat?.viewport(Number(message.viewport));
    } else if (message.type === 'call') {
      call(message);
    } else if (message.type === 'token') {
      asked.get(message.id)?.(message.token as string);
      asked.delete(message.id);
    }
  });
}
