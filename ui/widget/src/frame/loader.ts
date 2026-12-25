import type { EventName, InitOptions, Listener, Widget } from '../sdk';
import type { FrameState, methods } from './protocol';

import { safeLocale, translate } from '../i18n';
import { loaderHash, lookKeys, pick, read, version } from './protocol';

export type LoaderOptions = Partial<InitOptions> & { form?: string };

interface Api { init: (options?: LoaderOptions) => Widget; }

// NOTE: the server writes the bundle's content hash over the mark; scripts/deploy/widget-scripts.sh replaces this whole literal.
const bundlePath = 'inline.js?v=__INLINE_VERSION__';
const answerWait = 10_000;
const loadWait = 60_000;
const phoneWidth = 480;
const loopback = ['localhost', '127.0.0.1', '[::1]'];
const managed = ['position', 'inset', 'top', 'bottom', 'left', 'right', 'width', 'height', 'min-height', 'max-width', 'max-height', 'border-radius', 'box-shadow'];

const holder = window as unknown as { oagentWidget?: Api };

function serverOf(script: HTMLScriptElement): string | undefined {
  const given = script.getAttribute('data-api');
  if (given === null) {
    return new URL('../..', script.src).href.replace(/\/+$/, '');
  }
  try {
    const url = new URL(given);
    if (url.protocol === 'https:' || (url.protocol === 'http:' && loopback.includes(url.hostname))) {
      return url.href.replace(/\/+$/, '');
    }
  } catch {
    // NOTE: refused below.
  }
  console.error('oagent widget: data-api must be an https URL, or http on localhost.');
  return undefined;
}

function resolve(target: string | Element | undefined): Element | null {
  if (typeof target !== 'string') {
    return target ?? document.body;
  }
  try {
    return document.querySelector(target);
  } catch {
    return null;
  }
}

function listening() {
  const all = new Map<string, Set<Listener>>();
  return {
    add(name: string, listener: Listener): () => void {
      all.set(name, (all.get(name) ?? new Set()).add(listener));
      return () => all.get(name)?.delete(listener);
    },
    emit(name: string, detail: Record<string, unknown>): void {
      for (const listener of all.get(name) ?? []) {
        try {
          listener(detail);
        } catch {
          // NOTE: a host listener's failure must not break the chat.
        }
      }
    },
    names: (): string[] => [...all.keys()],
  };
}

const nothing: Widget = {
  open: () => {},
  close: () => {},
  hide: () => {},
  newThread: () => {},
  setConfig: () => {},
  logout: async () => false,
  destroy: () => {},
  on: () => () => {},
};

/** A handle whose calls wait for the bundle's own. */
function deferred() {
  const listeners = listening();
  const queue: ((widget: Partial<Widget>) => void)[] = [];
  const stranded: (() => void)[] = [];
  let real: Partial<Widget> | undefined;

  const run = (act: (widget: Partial<Widget>) => void): void => {
    if (real) {
      act(real);
    } else {
      queue.push(act);
    }
  };

  const handle: Widget = {
    open: () => run(widget => widget.open?.()),
    close: () => run(widget => widget.close?.()),
    hide: () => run(widget => widget.hide?.()),
    newThread: () => run(widget => widget.newThread?.()),
    setConfig: overrides => run(widget => widget.setConfig?.(overrides)),
    destroy: () => run(widget => widget.destroy?.()),
    logout: () => new Promise((done) => {
      stranded.push(() => done(false));
      run(widget => done(widget.logout?.() ?? false));
    }),
    on(name, listener) {
      let off: (() => void) | undefined;
      let gone = false;
      const forget = listeners.add(name, listener);
      run((widget) => {
        if (!gone) {
          off = widget.on?.(name, listener);
        }
      });
      return () => {
        gone = true;
        forget();
        off?.();
      };
    },
  };

  return {
    handle,
    attach(widget: Partial<Widget>): void {
      real = widget;
      queue.splice(0).forEach(act => act(widget));
    },
    fail(): void {
      queue.length = 0;
      listeners.emit('error', { status: 'unavailable' });
      stranded.splice(0).forEach(done => done());
    },
  };
}

function inlineForm(bundleUrl: URL, nonce: string): (options: LoaderOptions, mine: Api) => Widget {
  const waiting: { options: LoaderOptions, widget: ReturnType<typeof deferred> }[] = [];
  let bundle: Api | undefined;
  let tag: HTMLScriptElement | undefined;

  function load(mine: Api): void {
    tag = document.createElement('script');
    tag.dataset.oagentBundle = '';
    tag.nonce = nonce;
    const failed = (): void => {
      console.error(`oagent widget: ${bundleUrl.origin}${bundleUrl.pathname} did not load, so the chat is not shown.`);
      tag!.remove();
      tag = undefined;
      waiting.splice(0).forEach(({ widget }) => widget.fail());
    };
    tag.addEventListener('load', () => {
      // NOTE: a script that threw still loads, and leaves this loader's own global.
      if (holder.oagentWidget === mine) {
        failed();
        return;
      }
      bundle = holder.oagentWidget;
      holder.oagentWidget = mine;
      waiting.splice(0).forEach(({ options, widget }) => widget.attach(bundle!.init(options)));
    });
    tag.addEventListener('error', failed);
    tag.src = bundleUrl.href;
    document.head.append(tag);
  }

  return (options, mine) => {
    if (bundle) {
      return bundle.init(options);
    }
    const widget = deferred();
    waiting.push({ options, widget });
    if (!tag) {
      load(mine);
    }
    return widget.handle;
  };
}

interface Framed { element: Element | null; frame: HTMLIFrameElement; floating: boolean; handle: Widget; }

const frames = new Set<Framed>();

function frameForm(options: LoaderOptions): Widget {
  const { target, getToken, widget: id = '', baseUrl = '' } = options;
  const parent = resolve(target);
  if (!parent) {
    console.error('oagent widget: the target matches no element, so the chat is not shown.');
    return nothing;
  }
  // NOTE: a page swap can drop a frame and keep its parent; that handle drives nothing.
  [...frames].filter(one => !one.frame.isConnected).forEach(one => one.handle.destroy());
  const existing = [...frames].find(one => one.floating === !target && one.element === parent);
  if (existing) {
    return existing.handle;
  }

  const origin = new URL(baseUrl).origin;
  const listeners = listening();
  const look = pick(options, lookKeys);
  const results = new Map<number, (value: boolean) => void>();
  const queue: Record<string, unknown>[] = [];
  let shown: FrameState | undefined;
  let ready = false;
  let next = 0;
  let inerted: Element[] = [];
  let silent: ReturnType<typeof setTimeout> | undefined;
  let hidden = false;
  const element = document.createElement('iframe');
  const framed = { element: parent, frame: element, floating: !target } as Framed;
  element.title = translate(safeLocale(options.locale || document.documentElement.lang || navigator.language), 'title');
  element.src = `${baseUrl}/embed/${encodeURIComponent(id)}${loaderHash}`;
  const style = (name: string, value: string): void => element.style.setProperty(name, value, 'important');
  for (const [name, value] of [['border', '0'], ['background', 'transparent'], ['color-scheme', 'normal'], ['z-index', '2147483647'], ['visibility', 'hidden'], ['position', 'fixed'], ['width', '0'], ['height', '0']] as const) {
    style(name, value);
  }

  // NOTE: a 404, a 403 and a refused frame-ancestors all look alike from here: no answer.
  function wait(ms: number, gone: () => void): void {
    clearTimeout(silent);
    silent = setTimeout(() => {
      console.error(`oagent widget: ${baseUrl}/embed did not answer. Check that data-api, or the loader's address without it, names a server that serves /embed (its embed host, if it has one), and that this site is in the widget's allowed sites.`);
      gone();
      listeners.emit('error', { status: 'unavailable' });
    }, ms);
  }

  const post = (message: Record<string, unknown>): void => element.contentWindow?.postMessage({ oagent: version, ...message }, origin);
  const call = (method: (typeof methods)[number], args: unknown[] = [], extra: Record<string, unknown> = {}): void => {
    const message = { type: 'call', method, args, ...extra };
    if (ready) {
      post(message);
    } else if (method !== 'on') {
      queue.push(message);
    }
  };

  function hello(): void {
    ready = false;
    wait(answerWait, destroy);
    const font = getComputedStyle(target ? parent! : document.body).fontFamily;
    const locale = look.locale ?? (document.documentElement.lang || navigator.language);
    const open = shown ? shown.state === 'panel' : look.open;
    post({ type: 'init', viewport: window.innerWidth, options: { ...look, locale, open, font, signed: !!getToken } });
  }

  function inert(modal: boolean): void {
    inerted.forEach(other => other.removeAttribute('inert'));
    inerted = [];
    if (!modal) {
      return;
    }
    for (let node: Element = element; node.parentElement; node = node.parentElement) {
      for (const sibling of node.parentElement.children) {
        if (sibling !== node && !sibling.hasAttribute('inert')) {
          sibling.setAttribute('inert', '');
          inerted.push(sibling);
        }
      }
    }
  }

  function place(): void {
    if (!shown) {
      return;
    }
    const { state, layout } = shown;
    const side = shown.side === 'left' ? 'left' : 'right';
    const edge = `${Number(shown.edge) || 0}px`;
    const radius = `${Number(shown.radius) || 0}px`;
    const floating = layout === 'bubble' || layout === 'panel';
    const phone = floating && state === 'panel' && window.innerWidth < phoneWidth;
    managed.forEach(name => element.style.removeProperty(name));
    style('visibility', state === 'hidden' ? 'hidden' : 'visible');
    let box: Record<string, string>;
    if (!floating) {
      box = target
        ? { 'position': 'static', 'width': '100%', 'height': '100%', 'min-height': '320px' }
        : { position: 'fixed', top: '0', left: '0', width: '100%', height: '100%' };
    } else if (state !== 'panel') {
      box = { 'position': 'fixed', 'bottom': edge, [side]: edge, 'width': `${Number(shown.width) || 56}px`, 'height': '56px', 'border-radius': '28px', 'box-shadow': '0 6px 20px #00000040' };
    } else if (phone) {
      const height = window.visualViewport?.height;
      box = { position: 'fixed', top: '0', left: '0', width: '100%', height: height ? `${height}px` : '100%' };
    } else if (layout === 'bubble') {
      box = { 'position': 'fixed', 'bottom': edge, [side]: edge, 'width': '384px', 'height': '640px', 'max-width': 'calc(100vw - 40px)', 'max-height': 'calc(100vh - 40px)', 'border-radius': radius, 'box-shadow': '0 2px 4px #0000000f, 0 12px 32px #0003' };
    } else {
      box = { 'position': 'fixed', 'top': '0', [side]: '0', 'width': '420px', 'max-width': '100vw', 'height': '100%', 'box-shadow': '0 0 32px #0003' };
    }
    Object.entries(box).forEach(([name, value]) => style(name, value));
    inert(phone);
  }

  async function token(asked: unknown): Promise<void> {
    let got: unknown;
    try {
      got = await getToken!();
    } catch {
      // SECURITY: the host's error may carry its own secrets, so it goes no further.
    }
    post({ type: 'token', id: asked, token: typeof got === 'string' ? got : undefined });
  }

  function hear(event: MessageEvent): void {
    // SECURITY: only this frame's window counts, and only on the server's origin.
    if (event.source !== element.contentWindow || event.origin !== origin) {
      return;
    }
    const message = read(event.data);
    if (message?.type === 'ready') {
      ready = true;
      clearTimeout(silent);
      listeners.names().forEach(name => call('on', [name]));
      // NOTE: a reloaded page knows nothing of a hide, and a queued one is sent below.
      if (hidden && !queue.some(one => one.method === 'hide')) {
        call('hide');
      }
      queue.splice(0).forEach(post);
    } else if (message?.type === 'frame') {
      shown = message as unknown as FrameState;
      place();
    } else if (message?.type === 'token-request' && getToken) {
      void token(message.id);
    } else if (message?.type === 'event') {
      listeners.emit(String(message.name), (message.detail ?? {}) as Record<string, unknown>);
    } else if (message?.type === 'result') {
      results.get(message.id as number)?.(!!message.value);
      results.delete(message.id as number);
    }
  }

  const onResize = (): void => {
    post({ type: 'viewport', viewport: window.innerWidth });
    place();
  };

  function destroy(): void {
    clearTimeout(silent);
    window.removeEventListener('message', hear);
    window.removeEventListener('resize', onResize);
    window.visualViewport?.removeEventListener('resize', onResize);
    inert(false);
    element.remove();
    results.forEach(done => done(false));
    results.clear();
    frames.delete(framed);
  }

  const handle: Widget = {
    open: () => {
      hidden = false;
      call('open');
      element.focus();
    },
    close: () => call('close'),
    hide: () => {
      hidden = true;
      call('hide');
    },
    newThread: () => call('newThread'),
    setConfig: (overrides) => {
      Object.assign(look, pick(overrides, lookKeys));
      call('setConfig', [pick(overrides, lookKeys)]);
    },
    logout: () => new Promise((done) => {
      if (!element.isConnected) {
        done(false);
        return;
      }
      const asked = ++next;
      results.set(asked, done);
      call('logout', [], { id: asked });
    }),
    destroy,
    on: (name: EventName, listener: Listener) => {
      const known = listeners.names().includes(name);
      const off = listeners.add(name, listener);
      if (!known) {
        call('on', [name]);
      }
      return off;
    },
  };
  framed.handle = handle;

  wait(loadWait, destroy);
  window.addEventListener('message', hear);
  window.addEventListener('resize', onResize);
  window.visualViewport?.addEventListener('resize', onResize);
  element.addEventListener('load', hello);
  parent.append(element);
  frames.add(framed);
  return handle;
}

/** Runs what one loader tag asks for. */
export function start(script: HTMLScriptElement | null): void {
  // SECURITY: an element named currentScript in the page's HTML shadows document.currentScript.
  if (!(script instanceof HTMLScriptElement) || !script.src) {
    console.error('oagent widget: the loader cannot tell where it was loaded from. Add it as a script tag, with data-manual and without async to call init yourself.');
    return;
  }
  const base = serverOf(script);
  if (!base) {
    return;
  }
  const defaults: LoaderOptions = {
    widget: script.dataset.key,
    baseUrl: base,
    target: script.dataset.target,
    form: script.dataset.form,
  };
  if (!holder.oagentWidget) {
    const inline = inlineForm(new URL(bundlePath, script.src), script.nonce ?? '');
    const mine: Api = {
      init(options = {}) {
        const all = { ...defaults, ...options };
        return all.form === 'iframe' ? frameForm(all) : inline(all, mine);
      },
    };
    holder.oagentWidget = mine;
  }
  if (script.dataset.manual === undefined && script.dataset.key) {
    const auto = (): void => void holder.oagentWidget!.init(defaults);
    if (document.readyState === 'loading') {
      document.addEventListener('DOMContentLoaded', auto, { once: true });
    } else {
      auto();
    }
  }
}
