import type { ChatEvent, ChatOptions } from './chat';
import type { FrameState } from './frame/protocol';
import type { Layout, Scheme } from './theme';

import { computed, createApp, h, nextTick, reactive, ref, shallowRef, watch, watchEffect } from 'vue';
import { createChat } from './chat';
import { safeLocale } from './i18n';
import styles from './shell/styles.css?inline';
import Shell from './shell/Widget.vue';
import { resolveLook, themeProperties } from './theme';

/** The look and language a host page may set, at init and later. */
export interface Overrides {
  locale?: string;
  scheme?: Scheme | 'auto';
  layout?: Layout;
  side?: 'left' | 'right';
  theme?: unknown;
}

/** An unsent text and who wrote it. */
export interface Draft {
  text: string;
  signed: boolean;
  identity?: string;
}

export interface Renewal {
  /** A draft kept over the last reload. */
  draft?: Draft;
  /** Reloads, keeping draft, when the ticket is near its end; true once it did. */
  due: (draft: Draft) => boolean;
  /** Reloads at once, for a refused ticket; false when this page is that reload. */
  now: (draft: Draft, clicked?: boolean) => boolean;
  lapsed: () => boolean;
}

export interface InitOptions extends Omit<ChatOptions, 'emit' | 'locale' | 'lapsed' | 'newTicket'>, Overrides {
  /** Given by the iframe page under the loader, which sizes the frame by what this reports. */
  frame?: (state: FrameState) => void;
  /** Given by the iframe page, whose ticket ends. */
  renew?: Renewal;
  /** The element, or its selector, the widget lives in; floating layouts need none. */
  target?: string | Element;
  /** False hides the launcher, for a page that calls open itself. */
  launcher?: boolean;
  open?: boolean;
}

export type EventName = ChatEvent | 'error' | 'signin';
export type Listener = (detail: Record<string, unknown>) => void;

export interface Widget {
  open: () => void;
  close: () => void;
  hide: () => void;
  newThread: () => void;
  setConfig: (overrides: Overrides) => void;
  logout: () => Promise<boolean>;
  destroy: () => void;
  on: (name: EventName, listener: Listener) => () => void;
}

const phoneWidth = 480;
const renewEvery = 60_000;
const fallbackFont = 'system-ui, -apple-system, "Segoe UI", Roboto, sans-serif';

interface Instance {
  id: string;
  floating: boolean;
  /** The element the chat is in, after moving it back if it can; null once that left the page. */
  place: () => Element | null;
  widget: Widget & { viewport: (width: number) => void };
}

// NOTE: on the window, so a snippet run again after a page swap finds its instance.
function registry(): Set<Instance> {
  const holder = window as { __oagentWidgets?: Set<Instance> };
  holder.__oagentWidgets ??= new Set();
  return holder.__oagentWidgets;
}

function resolve(target: string | Element | undefined): Element | null {
  if (typeof target !== 'string') {
    return target ?? document.documentElement;
  }
  try {
    return document.querySelector(target);
  } catch {
    return null;
  }
}

const unsupported: Widget & { viewport: (width: number) => void } = {
  viewport: () => {},
  open: () => {},
  close: () => {},
  hide: () => {},
  newThread: () => {},
  setConfig: () => {},
  logout: async () => false,
  destroy: () => {},
  on: () => () => {},
};

/** Mounts one widget per element; a second call for an element returns the first one. */
export function init(options: InitOptions): Widget & { viewport: (width: number) => void } {
  const { target, launcher = true, frame, renew } = options;
  for (const instance of [...registry()]) {
    if (!instance.place()) {
      instance.widget.destroy();
    }
  }
  const found = resolve(target);
  if (!found) {
    console.error('oagent widget: the target matches no element, so the chat is not shown.');
    return unsupported;
  }
  const existing = [...registry()].find(instance => instance.floating === !target && instance.place() === found);
  if (existing) {
    if (existing.id !== options.widget) {
      console.warn('oagent widget: another widget is already on this element, so this one is not shown.');
    }
    return existing.widget;
  }
  if (!('adoptedStyleSheets' in Document.prototype)) {
    console.error('oagent widget: this browser has no adoptedStyleSheets, so the chat is not shown.');
    return unsupported;
  }

  const listeners = new Map<EventName, Set<Listener>>();
  const overrides = shallowRef<Overrides>({
    locale: options.locale,
    scheme: options.scheme,
    layout: options.layout,
    side: options.side,
    theme: options.theme,
  });
  const view = reactive({
    open: !!options.open,
    hidden: false,
    launcher,
    phone: !frame && window.innerWidth < phoneWidth,
    keyboard: false,
    locale: '',
    scheme: 'light' as Scheme,
    signinHandlers: 0,
    framed: !!frame,
    logoLost: false,
    draft: undefined as string | undefined,
    renew: renew && ((text: string) => renew.due(draftOf(text))),
  });

  function emit(name: EventName, detail: Record<string, unknown>): void {
    for (const listener of listeners.get(name) ?? []) {
      try {
        listener(detail);
      } catch {
        // NOTE: a host listener's failure must not break the chat.
      }
    }
  }

  const localeNow = (): string => safeLocale(overrides.value.locale || document.documentElement.lang || navigator.language || 'en-US');
  const chat = createChat({ ...options, locale: localeNow(), emit, lapsed: renew?.lapsed, newTicket: renew && ((text, clicked) => renew.now(draftOf(text), clicked)) });
  function draftOf(text: string): Draft {
    return { text, signed: !!options.getToken, identity: chat.state.identity };
  }
  /** SECURITY: a kept draft goes back to its writer only; a signed one needs both sides named. */
  function ownDraft({ text, signed, identity }: Draft): string | undefined {
    const now = chat.state.identity;
    const own = signed ? !!identity && identity === now : !identity || !now || identity === now;
    return signed === !!options.getToken && own ? text : undefined;
  }
  const dark = typeof matchMedia === 'function' ? matchMedia('(prefers-color-scheme: dark)') : undefined;
  const darkNow = ref(!!dark?.matches);
  const look = computed(() => resolveLook(chat.state.config, overrides.value));
  const floating = computed(() => look.value.layout === 'bubble' || look.value.layout === 'panel');

  const host = document.createElement('oagent-widget');
  const root = host.attachShadow({ mode: 'open' });
  const sheet = new CSSStyleSheet();
  sheet.replaceSync(styles);
  root.adoptedStyleSheets = [sheet];
  const mountPoint = document.createElement('div');
  root.append(mountPoint);

  function attach(): void {
    const parent = resolve(target);
    if (parent && host.parentNode !== parent) {
      parent.append(host);
    }
  }

  let inerted: Element[] = [];
  function setModal(modal: boolean): void {
    inerted.forEach(element => element.removeAttribute('inert'));
    inerted = [];
    if (!modal) {
      return;
    }
    for (let node: Element = host; node.parentElement; node = node.parentElement) {
      for (const sibling of node.parentElement.children) {
        if (sibling !== node && !sibling.hasAttribute('inert')) {
          sibling.setAttribute('inert', '');
          inerted.push(sibling);
        }
      }
    }
  }
  const modal = computed(() => floating.value && view.open && !view.hidden && view.phone);

  const shell = ref<InstanceType<typeof Shell>>();
  let destroyed = false;

  function open(): void {
    if (destroyed) {
      return;
    }
    view.hidden = false;
    view.open = true;
    if (chat.state.status === 'signin') {
      void chat.start();
    }
    void nextTick(() => shell.value?.focusComposer());
  }

  function close(): void {
    view.open = false;
    void nextTick(() => shell.value?.focusLauncher());
  }

  const app = createApp({
    setup: () => () => h(Shell, {
      ref: shell,
      chat,
      view,
      look: look.value,
      onOpen: open,
      onClose: close,
      onSignin: () => emit('signin', {}),
      onLogoLost: (lost: boolean) => {
        view.logoLost = lost;
      },
    }),
  });

  const scheme = (): Scheme => {
    const wanted = overrides.value.scheme ?? 'auto';
    if (wanted === 'light' || wanted === 'dark') {
      return wanted;
    }
    return darkNow.value ? 'dark' : 'light';
  };

  const stops: (() => void)[] = [
    watchEffect(() => {
      view.locale = localeNow();
      view.scheme = scheme();
      chat.setLocale(view.locale);
    }),
    watchEffect(() => {
      host.dataset.layout = look.value.layout;
      // NOTE: with no target a page layout covers the window, and so does a container in the loader's frame.
      host.toggleAttribute('data-inline', target ? ['container', 'page'].includes(look.value.layout) : look.value.layout === 'container' && !frame);
      const around = (target && host.parentElement) || document.body || document.documentElement;
      const site = getComputedStyle(around).fontFamily || fallbackFont;
      for (const [name, value] of Object.entries(themeProperties(look.value, view.scheme, site))) {
        host.style.setProperty(name, value, 'important');
      }
    }),
    watch(modal, setModal, { flush: 'post' }),
    watch(() => chat.state.status, (status) => {
      if (status === 'failed' || status === 'unavailable') {
        emit('error', { status });
      }
    }),
  ];

  if (renew?.draft) {
    let kept: Draft | undefined = renew.draft;
    stops.push(watch(() => chat.state.status, (status) => {
      if (status !== 'loading' && kept) {
        view.draft = ownDraft(kept);
        kept = undefined;
      }
    }, { immediate: true }));
  }

  if (frame) {
    stops.push(watch(() => {
      const { layout, side, edge, radius, launcherText, logo } = look.value;
      const status = chat.state.status;
      const closed = floating.value && !view.open;
      const button = view.launcher && status !== 'unavailable' && (status !== 'loading' || !!chat.state.config);
      const state: FrameState['state'] = view.hidden || (closed && !button) ? 'hidden' : closed ? 'launcher' : 'panel';
      return JSON.stringify([state, layout, side, edge, radius, launcherText, logo, view.logoLost, view.locale]);
    }, (next) => {
      const [state, layout, side, edge, radius] = JSON.parse(next) as [FrameState['state'], string, string, number, number];
      frame({ state, layout, side, edge, radius, width: root.querySelector<HTMLElement>('.launcher')?.offsetWidth ?? 0 });
    }, { flush: 'post', immediate: true }));
  }

  // NOTE: a reload mid-reply would lose it from the screen, so only a quiet chat looks.
  const checkRenewal = (): void => {
    const { status, offline, items } = chat.state;
    if (offline || ['loading', 'streaming', 'tool', 'approval'].includes(status)) {
      return;
    }
    const last = items.at(-1);
    const failed = status === 'failed' && last?.kind === 'message' && last.role === 'user' ? last.text : '';
    renew!.due(draftOf(shell.value?.draftText() || failed));
  };
  if (renew) {
    const timer = setInterval(checkRenewal, renewEvery);
    document.addEventListener('visibilitychange', checkRenewal);
    stops.push(() => {
      clearInterval(timer);
      document.removeEventListener('visibilitychange', checkRenewal);
    });
  }

  const onResize = (): void => {
    if (frame) {
      return;
    }
    view.phone = window.innerWidth < phoneWidth;
    const viewport = window.visualViewport;
    view.keyboard = !!viewport && window.innerHeight - viewport.height > 150;
    if (view.phone && viewport) {
      host.style.setProperty('--oa-vh', `${viewport.height}px`, 'important');
    } else {
      host.style.removeProperty('--oa-vh');
    }
  };
  const onScheme = (): void => {
    darkNow.value = !!dark?.matches;
  };
  window.addEventListener('resize', onResize);
  window.visualViewport?.addEventListener('resize', onResize);
  dark?.addEventListener('change', onScheme);

  // NOTE: a page swap can drop the host element or its target; the chat moves back and keeps its state.
  const observer = new MutationObserver(() => {
    if (!host.isConnected) {
      attach();
      if (modal.value) {
        setModal(true);
      }
    }
  });

  attach();
  observer.observe(document.documentElement, { childList: true, subtree: true });
  app.mount(mountPoint);
  if (view.open) {
    setModal(modal.value);
  }

  const instance: Instance = {
    id: options.widget,
    floating: !target,
    place: () => {
      if (!host.isConnected) {
        attach();
      }
      return host.isConnected ? host.parentElement : null;
    },
    widget: undefined as unknown as Instance['widget'],
  };
  const widget = {
    viewport: (width: number) => {
      view.phone = width < phoneWidth;
    },
    open,
    close,
    hide: () => {
      view.open = false;
      view.hidden = true;
    },
    newThread: () => chat.newChat(),
    setConfig: (next: Overrides) => {
      overrides.value = { ...overrides.value, ...next };
    },
    logout: () => chat.logout(),
    destroy: () => {
      if (destroyed) {
        return;
      }
      destroyed = true;
      observer.disconnect();
      stops.forEach(stop => stop());
      window.removeEventListener('resize', onResize);
      window.visualViewport?.removeEventListener('resize', onResize);
      dark?.removeEventListener('change', onScheme);
      setModal(false);
      app.unmount();
      chat.destroy();
      host.remove();
      registry().delete(instance);
    },
    on: (name: EventName, listener: Listener) => {
      const set = listeners.get(name) ?? new Set();
      listeners.set(name, set.add(listener));
      view.signinHandlers = listeners.get('signin')?.size ?? 0;
      return () => {
        set.delete(listener);
        view.signinHandlers = listeners.get('signin')?.size ?? 0;
      };
    },
  };
  instance.widget = widget;
  registry().add(instance);
  void chat.start();
  return widget;
}
