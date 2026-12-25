// @vitest-environment happy-dom
import type { InitOptions, Widget } from './sdk';

import { flushPromises } from '@vue/test-utils';
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest';
import { nextTick } from 'vue';
import { init } from './sdk';
import { fakeServer, finished, interrupted, json, memoryStorage, offlineError, refusal, reply, sse, started, token } from './testing/server';

type Server = ReturnType<typeof fakeServer>;

const made: Widget[] = [];
const events = new EventTarget();

beforeEach(() => {
  document.documentElement.innerHTML = '<head></head><body><main>page</main></body>';
  Object.defineProperty(window, 'innerWidth', { configurable: true, value: 1200 });
});

afterEach(() => {
  made.splice(0).forEach(widget => widget.destroy());
  vi.useRealTimers();
});

async function settle(): Promise<void> {
  for (let i = 0; i < 5; i++) {
    await flushPromises();
    await nextTick();
  }
}

async function mount(server: Server, options: Partial<InitOptions> = {}): Promise<Widget> {
  const widget = init({ widget: 'wg1', baseUrl: 'https://api.example', fetch: server.fetch, storage: memoryStorage(), events, locale: 'en-US', sleep: async () => {}, ...options });
  made.push(widget);
  await settle();
  return widget;
}

const host = () => document.querySelector('oagent-widget') as HTMLElement;
const root = () => host().shadowRoot!;
const $ = <T extends Element = HTMLElement>(selector: string) => root().querySelector<T & HTMLElement>(selector);
const text = () => root().textContent ?? '';
const button = (name: string) => [...root().querySelectorAll('button, a')].find(b => (b.getAttribute('aria-label') ?? b.textContent!.trim()) === name) as HTMLElement | undefined;

async function click(name: string): Promise<void> {
  const found = button(name);
  expect(found, name).toBeTruthy();
  found!.click();
  await settle();
}

async function type(value: string): Promise<HTMLTextAreaElement> {
  const area = $<HTMLTextAreaElement>('textarea')!;
  area.value = value;
  area.dispatchEvent(new Event('input'));
  await nextTick();
  return area;
}

async function press(target: Element, key: string, extra: KeyboardEventInit = {}): Promise<KeyboardEvent> {
  const event = new KeyboardEvent('keydown', { key, bubbles: true, composed: true, cancelable: true, ...extra });
  target.dispatchEvent(event);
  await settle();
  return event;
}

async function say(value: string): Promise<void> {
  const area = await type(value);
  await press(area, 'Enter');
}

describe('launcher and panel', () => {
  it('opens from the launcher, focuses the composer and closes with Escape back to the launcher', async () => {
    await mount(fakeServer());
    expect($('.panel')).toBeNull();
    await click('Open chat: Assistant');
    expect($('.panel')!.getAttribute('role')).toBe('dialog');
    expect($('.panel')!.getAttribute('aria-modal')).toBeNull();
    expect(root().activeElement).toBe($('textarea'));
    expect(text()).toContain('Hi, how can we help?');
    await press($('textarea')!, 'Escape');
    expect($('.panel')).toBeNull();
    expect(root().activeElement).toBe($('.launcher'));
  });

  it('keeps its keys from the host page', async () => {
    const seen = vi.fn();
    document.addEventListener('keydown', seen);
    const widget = await mount(fakeServer());
    widget.open();
    await settle();
    await press($('textarea')!, '/');
    expect(seen).not.toHaveBeenCalled();
    document.removeEventListener('keydown', seen);
  });

  it('hides everything until opened again, and can have no launcher', async () => {
    const widget = await mount(fakeServer(), { launcher: false });
    expect($('.launcher')).toBeNull();
    widget.open();
    await settle();
    expect($('.panel')).not.toBeNull();
    widget.close();
    widget.hide();
    await settle();
    expect($('.panel')).toBeNull();
  });

  it('shows the config’s title, texts, side, launcher text and https logo', async () => {
    const server = fakeServer();
    server.always('GET config', () => json({ enabled: true, anonymous: true, config: { side: 'left', launcher_text: 'Help', logo_url: 'https://a.example/l.png', texts: { 'en-US': { title: 'Shop help', greeting: 'Hello', lead: 'Ask.', suggestions: ['Where is it?'] } } } }));
    await mount(server);
    expect($('.launcher')!.textContent).toContain('Help');
    expect($('.launcher img')!.getAttribute('src')).toBe('https://a.example/l.png');
    expect($('.oa')!.classList.contains('left')).toBe(true);
    await click('Help');
    expect($('h2')!.textContent).toBe('Shop help');
    await click('Where is it?');
    expect(server.to('POST runs')[0]!.body.messages[0].content).toBe('Where is it?');
  });

  it.each(['container', 'page'])('fills its target in the %s layout, with no launcher, close button or Escape', async (layout) => {
    const server = fakeServer();
    server.always('GET config', () => json({ enabled: true, anonymous: true, config: { layout } }));
    document.body.innerHTML = '<div id="slot"></div>';
    await mount(server, { target: '#slot' });
    expect(host().parentElement!.id).toBe('slot');
    expect($('.launcher')).toBeNull();
    expect($('.panel')!.getAttribute('role')).toBe('region');
    expect(button('Close chat')).toBeUndefined();
    await press($('textarea')!, 'Escape');
    expect($('.panel')).not.toBeNull();
  });

  it('renders nothing for a switched-off widget', async () => {
    const server = fakeServer();
    server.always('GET config', () => json({ enabled: false }));
    await mount(server);
    expect($('.launcher')).toBeNull();
    expect($('.panel')).toBeNull();
  });
});

describe('phone', () => {
  it('is modal: the page behind is inert, focus goes to the panel and stays inside', async () => {
    Object.defineProperty(window, 'innerWidth', { configurable: true, value: 390 });
    const widget = await mount(fakeServer());
    widget.open();
    await settle();
    expect($('.panel')!.getAttribute('aria-modal')).toBe('true');
    expect(root().activeElement).toBe($('.panel'));
    expect(document.body.hasAttribute('inert')).toBe(true);
    const focusable = [...root().querySelectorAll<HTMLElement>('.panel button:not([disabled]), .panel textarea, .panel a, .panel [tabindex="0"]')].filter(el => !el.hidden);
    focusable.at(-1)!.focus();
    const forward = await press(root().activeElement!, 'Tab');
    expect(forward.defaultPrevented).toBe(true);
    expect(root().activeElement).toBe(focusable[0]);
    await press(focusable[0]!, 'Tab', { shiftKey: true });
    expect(root().activeElement).toBe(focusable.at(-1));
    widget.close();
    await settle();
    expect(document.body.hasAttribute('inert')).toBe(false);
  });

  it('leaves an already inert element inert, and releases on destroy', async () => {
    Object.defineProperty(window, 'innerWidth', { configurable: true, value: 390 });
    document.body.insertAdjacentHTML('afterend', '<div id="x" inert></div>');
    const widget = await mount(fakeServer());
    widget.open();
    await settle();
    widget.destroy();
    expect(document.body.hasAttribute('inert')).toBe(false);
    expect(document.querySelector('#x')!.hasAttribute('inert')).toBe(true);
  });
});

describe('conversation', () => {
  async function opened(server = fakeServer(), options: Partial<InitOptions> = {}) {
    const widget = await mount(server, options);
    widget.open();
    await settle();
    return { server, widget };
  }

  it('sends on Enter, not on Shift+Enter or during composition, and announces the reply once', async () => {
    const { server } = await opened();
    const area = await type('hi');
    await press(area, 'Enter', { shiftKey: true });
    await press(area, 'Enter', { isComposing: true });
    expect(server.to('POST runs')).toHaveLength(0);
    await press(area, 'Enter');
    expect(server.to('POST runs')).toHaveLength(1);
    expect(area.value).toBe('');
    expect($('.me')!.textContent).toContain('hi');
    expect($('.bot')!.textContent).toContain('Hello');
    expect($('[role=log]')!.getAttribute('aria-live')).toBe('off');
    expect($('.sr[role=status]')!.textContent).toBe('Hello');
  });

  it('renders a reply’s markdown without HTML', async () => {
    const server = fakeServer();
    server.on('POST runs', () => sse([started, ...reply('**b** <img src=x onerror=alert(1)>'), finished]));
    await opened(server);
    await say('hi');
    expect($('.bot strong')!.textContent).toBe('b');
    expect($('.bot img')).toBeNull();
  });

  it('shows a running tool and a Stop button that cancels', async () => {
    const server = fakeServer();
    let end!: () => void;
    server.on('POST runs', () => new Response(new ReadableStream({
      start(controller) {
        const send = (event: object) => controller.enqueue(new TextEncoder().encode(`data: ${JSON.stringify(event)}\n\n`));
        send(started);
        send({ type: 'TOOL_CALL_START', toolCallId: 'a', toolCallName: '' });
        end = () => {
          send({ type: 'RUN_ERROR', code: 'cancelled' });
          controller.close();
        };
      },
    })));
    server.on('POST cancel', () => {
      end();
      return json({}, 202);
    });
    await opened(server);
    await say('hi');
    expect($('.tool')!.textContent).toContain('Working on it');
    expect($('.tool .spin')).not.toBeNull();
    await click('Stop reply');
    expect(server.to('POST cancel')).toHaveLength(1);
    expect(text()).toContain('You stopped this reply.');
    expect($('.tool .spin')).toBeNull();
    expect(text()).not.toContain('Working on it');
  });

  it('offers Try again only when the reply can be asked again safely', async () => {
    const server = fakeServer();
    server.on('POST runs', () => sse([started, { type: 'RUN_ERROR' }]));
    server.on('POST runs', () => sse([started, { type: 'TOOL_CALL_START', toolCallId: 'a' }, { type: 'RUN_ERROR' }]));
    await opened(server);
    await say('hi');
    expect($('.fail')!.textContent).toContain('We could not get a reply. Your question is saved.');
    await click('Try again');
    expect($('.fail')!.textContent).toContain('We could not finish this reply. Please ask again.');
    expect(button('Try again')).toBeUndefined();
  });

  it('keeps the draft offline and says so', async () => {
    const { server } = await opened();
    events.dispatchEvent(new Event('offline'));
    await settle();
    expect(text()).toContain('You are offline. We will reconnect on our own.');
    expect($('textarea')!.getAttribute('placeholder')).toBe('Write now, send when online');
    await say('later');
    expect(server.to('POST runs')).toHaveLength(0);
    expect($<HTMLTextAreaElement>('textarea')!.value).toBe('later');
    events.dispatchEvent(new Event('online'));
    await settle();
  });

  it('keeps the text of a send the server refused for a pending approval', async () => {
    const server = fakeServer();
    server.on('POST runs', () => refusal(409, 'APR001'));
    await opened(server);
    await say('do not lose me');
    expect($<HTMLTextAreaElement>('textarea')!.value).toBe('do not lose me');
    expect($('.me')).toBeNull();
  });

  it.each([['alice', 'unsent'], ['bob', '']])('hides the draft at sign-in and, back as %s, shows "%s"', async (next, draft) => {
    const host = { user: 'alice' as string | undefined };
    const server = fakeServer();
    await opened(server, { getToken: async () => (host.user ? token({ a: host.user }) : '') });
    await say('first');
    host.user = undefined;
    server.on('POST runs', () => refusal(401, 'GEN002'));
    await say('unsent');
    expect($('textarea')).toBeNull();
    expect(text()).not.toContain('first');
    host.user = next;
    made[0]!.open();
    await settle();
    expect($<HTMLTextAreaElement>('textarea')!.value).toBe(draft);
  });

  it('asks a signed visitor to approve, then continues', async () => {
    const server = fakeServer();
    server.on('POST runs', () => sse([started, interrupted]));
    await opened(server, { getToken: async () => token() });
    await say('refund me');
    expect($('.approve')!.textContent).toContain('Nothing happens until you approve.');
    expect($('.approve dt')!.textContent).toBe('amount');
    expect($('.approve dd')!.textContent!.trim()).toBe('5');
    expect($('textarea')!.hasAttribute('disabled')).toBe(true);
    expect($('textarea')!.getAttribute('placeholder')).toBe('Answer the request above first');
    await click('Approve');
    expect(server.to('POST runs')[1]!.body.resume[0].payload).toEqual({ approved: true });
    expect($('.approve')).toBeNull();
  });

  it('shows every approval line once, the tool apart from its arguments', async () => {
    const message = 'shop · start_return\norder: R-1\nnote: due: Monday\nmeta: {"a":1}\n+1 more not shown';
    const server = fakeServer();
    server.on('POST runs', () => sse([started, { ...finished, outcome: { type: 'interrupt', interrupts: [
      { id: 'i1', message, expiresAt: '2030-01-01T00:00:00Z' },
      { id: 'i2', message, expiresAt: '2030-01-01T00:00:00Z' },
    ] } }]));
    await opened(server, { getToken: async () => token() });
    await say('return it');
    const all = (selector: string) => [...root().querySelectorAll(selector)].map(element => element.textContent!.trim());
    expect(all('.approve .plain')).toEqual(['shop · start_return', '+1 more not shown']);
    expect(all('.approve dt')).toEqual(['order', 'note', 'meta']);
    expect(all('.approve dd')).toEqual(['R-1', 'due: Monday', '{"a":1}']);
  });

  it.each([['a question', {}], ['the ended state', { ended: true }]])('keeps the footer in the page’s column for %s', async (_, { ended }: { ended?: boolean }) => {
    const server = fakeServer();
    await opened(server, { layout: 'page' });
    if (ended) {
      server.on('POST sessions', () => json({ token: token(), visitor: 'wvs_a', epoch: 0, identity: 'anon-id' }));
      server.on('POST sessions', () => json({ token: token(), visitor: 'wvs_a', epoch: 1, identity: 'anon-id' }));
      server.on('POST runs', () => refusal(401, 'GEN002'));
      await say('hi');
      expect(text()).toContain('This chat has ended');
    }
    expect($('.foot > .col')).not.toBeNull();
  });

  it('declines', async () => {
    const server = fakeServer();
    server.on('POST runs', () => sse([started, interrupted]));
    await opened(server, { getToken: async () => token() });
    await say('refund me');
    await click('Decline');
    expect(server.to('POST runs')[1]!.body.resume[0].payload).toEqual({ approved: false });
  });

  it('starts a new chat and goes back to the last one', async () => {
    const { server } = await opened();
    expect(button('New chat')).toBeUndefined();
    await say('first');
    await click('New chat');
    expect($('.me')).toBeNull();
    server.on('GET messages', () => json({ messages: [{ message: { id: 'm', role: 'user', content: 'first' } }] }));
    await click('Back to your last chat');
    expect($('.me')!.textContent).toContain('first');
  });

  it('shows the ended state with a way to start over', async () => {
    const { server } = await opened();
    await say('first');
    server.on('POST runs', () => refusal(401, 'GEN002'));
    server.on('POST sessions', () => json({ token: token({ e: 1 }), visitor: 'wvs_secret', epoch: 1, identity: 'i' }));
    await say('second');
    expect(text()).toContain('This chat has ended');
    expect($('textarea')).toBeNull();
    await click('Start a new chat');
    expect($('textarea')).not.toBeNull();
  });

  it('says when the assistant is back after the daily cap, with the contact link', async () => {
    vi.useFakeTimers({ toFake: ['Date', 'setTimeout', 'clearTimeout'], now: new Date('2026-12-25T10:00:00Z') });
    const server = fakeServer();
    server.always('GET config', () => json({ enabled: true, anonymous: true, config: { contact_url: 'mailto:help@a.example' } }));
    server.on('POST runs', () => refusal(429, 'WGT001', { retryAfter: 14 * 3600 }));
    const widget = init({ widget: 'wg1', baseUrl: 'https://api.example', fetch: server.fetch, storage: memoryStorage(), events, locale: 'en-US' });
    made.push(widget);
    widget.open();
    await vi.advanceTimersByTimeAsync(1);
    await settleFake();
    await sayFake('hi');
    expect(text()).toContain('It has reached its limit for today.');
    expect(text()).toMatch(/The assistant is back (tomorrow )?at /);
    expect(button('Contact us')!.getAttribute('href')).toBe('mailto:help@a.example');
    await vi.advanceTimersByTimeAsync(14 * 3600_000 + 1000);
    await settleFake();
    expect($('textarea')).not.toBeNull();
  });

  async function settleFake(): Promise<void> {
    for (let i = 0; i < 20; i++) {
      await vi.advanceTimersByTimeAsync(0);
      await nextTick();
    }
  }
  async function sayFake(value: string): Promise<void> {
    const area = await type(value);
    area.dispatchEvent(new KeyboardEvent('keydown', { key: 'Enter', bubbles: true, cancelable: true }));
    await settleFake();
  }

  it('asks for sign-in: the event, or the config’s link when nobody listens', async () => {
    const server = fakeServer();
    server.always('GET config', () => json({ enabled: true, signed: true, config: { sign_in_url: 'https://a.example/in' } }));
    const opener = vi.spyOn(window, 'open').mockReturnValue(null);
    const { widget } = await opened(server);
    expect(text()).toContain('Sign in to chat');
    await click('Sign in');
    expect(opener).toHaveBeenCalledWith('https://a.example/in', '_blank', 'noopener,noreferrer');
    const listener = vi.fn();
    widget.on('signin', listener);
    await click('Sign in');
    expect(listener).toHaveBeenCalledTimes(1);
    expect(opener).toHaveBeenCalledTimes(1);
    opener.mockRestore();
  });

  it('tries the host’s token again when opened after signing in', async () => {
    let signedIn = false;
    const getToken = async () => (signedIn ? token() : '');
    const { widget } = await opened(fakeServer(), { getToken });
    expect(text()).toContain('Sign in to chat');
    signedIn = true;
    widget.close();
    widget.open();
    await settle();
    expect(text()).toContain('Hi, how can we help?');
  });

  it('offers to retry when it could not start', async () => {
    const server = fakeServer();
    server.on('GET config', offlineError);
    await mount(server);
    await click('Open chat: Assistant');
    await click('Try again');
    expect(text()).toContain('Hi, how can we help?');
  });

  it('speaks Indonesian, and follows setConfig at run time', async () => {
    const { widget } = await opened(fakeServer(), { locale: 'id-ID' });
    expect(text()).toContain('Halo, ada yang bisa dibantu?');
    widget.setConfig({ locale: 'en-US', scheme: 'dark', theme: { radius: 4, light: { accent: 'url(x)' } } });
    await settle();
    expect(text()).toContain('Hi, how can we help?');
    expect(host().style.getPropertyValue('--oa-radius')).toBe('4px');
    expect(host().style.getPropertyPriority('--oa-radius')).toBe('important');
    expect(host().style.getPropertyValue('--oa-accent')).toBe('#f4f4f5');
    expect($('.oa')!.getAttribute('data-scheme')).toBe('dark');
  });
});

describe('sdk', () => {
  it('has one instance per mount target', async () => {
    document.body.innerHTML = '<div id="a"></div><div id="b"></div>';
    const server = fakeServer();
    const first = await mount(server);
    expect(await mount(server)).toBe(first);
    const second = await mount(server, { target: '#a' });
    expect(second).not.toBe(first);
    expect(document.querySelectorAll('oagent-widget')).toHaveLength(2);
    second.destroy();
    expect(document.querySelectorAll('oagent-widget')).toHaveLength(1);
    expect(await mount(server, { target: '#a' })).not.toBe(second);
  });

  it('survives a body swap and client navigation, keeping the chat', async () => {
    const widget = await mount(fakeServer());
    widget.open();
    await settle();
    await say('hi');
    document.body.innerHTML = '<p>another page</p>';
    document.documentElement.replaceChild(document.createElement('body'), document.body);
    history.pushState({}, '', '/other');
    await settle();
    expect(host().isConnected).toBe(true);
    expect(text()).toContain('Hello');
    host().remove();
    await settle();
    expect(host()?.isConnected).toBe(true);
  });

  it('moves into the new copy of its target after a swap', async () => {
    document.body.innerHTML = '<div id="slot"></div>';
    await mount(fakeServer(), { target: '#slot' });
    const kept = host();
    document.body.innerHTML = '<div id="slot"></div>';
    await settle();
    expect(document.querySelector('#slot')!.firstElementChild).toBe(kept);
  });

  it('emits ready, message, tool, session and error without any credential', async () => {
    const server = fakeServer();
    server.on('POST runs', () => sse([started, { type: 'TOOL_CALL_START', toolCallId: 'a' }, { type: 'TOOL_CALL_RESULT', toolCallId: 'a', content: '{"state":"done"}' }, ...reply('Yo'), finished]));
    const seen: [string, unknown][] = [];
    const widget = init({ widget: 'wg1', baseUrl: 'https://api.example', fetch: server.fetch, storage: memoryStorage(), events, getToken: async () => token({ a: 'u' }) });
    made.push(widget);
    for (const name of ['ready', 'message', 'tool', 'session', 'error'] as const) {
      widget.on(name, detail => seen.push([name, detail]));
    }
    widget.open();
    await settle();
    await say('hi');
    await widget.logout();
    await settle();
    expect(seen.map(([name]) => name)).toEqual(['ready', 'session', 'message', 'tool', 'tool', 'message', 'session']);
    expect(seen[2]![1]).toMatchObject({ role: 'user', text: 'hi' });
    expect(seen[5]![1]).toMatchObject({ role: 'assistant', text: 'Yo' });
    expect(JSON.stringify(seen)).not.toMatch(/wst_|wvs_/);
  });

  it('reports a failure as an error event, and a throwing listener changes nothing', async () => {
    const server = fakeServer();
    server.on('POST runs', () => refusal(500, 'GEN900'));
    const errors: unknown[] = [];
    const widget = await mount(server);
    widget.on('error', () => {
      throw new Error('host bug');
    });
    const off = widget.on('error', detail => errors.push(detail));
    widget.open();
    await settle();
    await say('hi');
    expect(errors).toEqual([{ status: 'failed' }]);
    off();
    expect($('.fail')).not.toBeNull();
  });

  it('takes no page context and sends none', async () => {
    const server = fakeServer();
    const widget = await mount(server);
    expect(widget).not.toHaveProperty('setContext');
    widget.open();
    await settle();
    await say('hi');
    expect(server.to('POST runs')[0]!.body).not.toHaveProperty('context');
  });

  it('newThread starts over, logout clears, and nothing works after destroy', async () => {
    const server = fakeServer();
    const widget = await mount(server);
    widget.open();
    await settle();
    await say('hi');
    widget.newThread();
    await settle();
    expect($('.me')).toBeNull();
    await say('two');
    await widget.logout();
    await settle();
    expect($('.me')).toBeNull();
    widget.destroy();
    expect(document.querySelector('oagent-widget')).toBeNull();
    widget.open();
    widget.destroy();
    expect(document.querySelector('oagent-widget')).toBeNull();
  });

  it('adopts one stylesheet and adds no style element', async () => {
    await mount(fakeServer());
    expect(root().adoptedStyleSheets).toHaveLength(1);
    expect(root().querySelector('style')).toBeNull();
  });

  it('says so in the console and mounts nothing without adopted stylesheets', async () => {
    const error = vi.spyOn(console, 'error').mockImplementation(() => {});
    let owner: object = Document.prototype;
    while (!Object.getOwnPropertyDescriptor(owner, 'adoptedStyleSheets')) {
      owner = Object.getPrototypeOf(owner) as object;
    }
    const original = Object.getOwnPropertyDescriptor(owner, 'adoptedStyleSheets')!;
    delete (owner as { adoptedStyleSheets?: unknown }).adoptedStyleSheets;
    const server = fakeServer();
    const widget = init({ widget: 'wg1', baseUrl: 'https://api.example', fetch: server.fetch });
    await settle();
    widget.open();
    expect(document.querySelector('oagent-widget')).toBeNull();
    expect(server.calls).toHaveLength(0);
    expect(error).toHaveBeenCalledWith(expect.stringContaining('adoptedStyleSheets'));
    Object.defineProperty(owner, 'adoptedStyleSheets', original);
    error.mockRestore();
  });
});

describe('leaving the modal state', () => {
  const inert = () => !!document.querySelector('[inert]');

  async function modal(server = fakeServer(), options: Partial<InitOptions> = {}) {
    Object.defineProperty(window, 'innerWidth', { configurable: true, value: 390 });
    const widget = await mount(server, options);
    widget.open();
    await settle();
    expect(inert()).toBe(true);
    return widget;
  }

  it.each(['close', 'hide', 'destroy'] as const)('releases the page on %s', async (way) => {
    const widget = await modal();
    widget[way]();
    await settle();
    expect(inert()).toBe(false);
  });

  it('releases the page when a send finds the widget gone', async () => {
    const server = fakeServer();
    server.on('POST runs', () => refusal(404, 'WGT002'));
    await modal(server);
    await say('hi');
    expect(text()).toContain('This chat isn’t available right now.');
    await click('Close chat');
    expect($('.panel')).toBeNull();
    expect(inert()).toBe(false);
  });

  it('releases the page on close after a failed reply', async () => {
    const server = fakeServer();
    server.on('POST runs', () => refusal(500, 'GEN900'));
    const widget = await modal(server);
    await say('hi');
    widget.close();
    await settle();
    expect(inert()).toBe(false);
  });

  it('releases the page when the element is removed with its target', async () => {
    document.body.innerHTML = '<main>page</main><div id="slot"></div>';
    await modal(fakeServer(), { target: document.querySelector('#slot')!, layout: 'bubble' });
    document.querySelector('#slot')!.remove();
    await settle();
    expect(inert()).toBe(false);
  });

  it('releases the page when resized to a desktop', async () => {
    await modal();
    Object.defineProperty(window, 'innerWidth', { configurable: true, value: 1200 });
    window.dispatchEvent(new Event('resize'));
    await settle();
    expect(inert()).toBe(false);
  });
});

describe('the rest of the review', () => {
  async function opened(server = fakeServer(), options: Partial<InitOptions> = {}) {
    const widget = await mount(server, options);
    widget.open();
    await settle();
    return { widget, server };
  }
  const asks = (message: string) => ({ ...finished, outcome: { type: 'interrupt', interrupts: [{ id: 'v_i1', message, expiresAt: '2030-01-01T00:00:00Z' }] } });
  const draft = () => $<HTMLTextAreaElement>('textarea')!.value;
  const signedIn = { getToken: async () => token() };

  it('drops the spoken reply on logout', async () => {
    await opened();
    await say('hi');
    expect($('.oa > [role="status"]')!.textContent).toContain('Hello');
    await made[0]!.logout();
    await settle();
    expect($('.oa > [role="status"]')!.textContent!.trim()).toBe('');
  });

  it('ignores the second click of a double click on Stop', async () => {
    const server = fakeServer();
    server.on('POST runs', () => new Response(new ReadableStream({
      start: controller => controller.enqueue(new TextEncoder().encode(`data: ${JSON.stringify(started)}\n\n`)),
    })));
    await opened(server);
    await say('hi');
    $('[aria-label="Stop reply"]')!.dispatchEvent(new MouseEvent('click', { bubbles: true, detail: 2 }));
    await settle();
    expect(server.to('POST cancel')).toHaveLength(0);
    $('[aria-label="Stop reply"]')!.dispatchEvent(new MouseEvent('click', { bubbles: true, detail: 1 }));
    await settle();
    expect(server.to('POST cancel')).toHaveLength(1);
  });

  it('shows the top of a tall approval', async () => {
    const rect = vi.spyOn(Element.prototype, 'getBoundingClientRect').mockImplementation(function (this: Element) {
      return { top: this.classList.contains('approve') ? 500 : 100 } as DOMRect;
    });
    const server = fakeServer();
    server.on('POST runs', () => sse([started, interrupted]));
    await opened(server, signedIn);
    await say('refund me');
    expect($('.log')!.scrollTop).toBe(400);
    rect.mockRestore();
  });

  it('falls back to English for a locale tag it cannot use', async () => {
    document.documentElement.lang = 'not a tag';
    const server = fakeServer();
    server.on('POST runs', () => refusal(429, 'WGT001'));
    await opened(server, { locale: undefined });
    await say('hi');
    expect($('.oa')!.getAttribute('lang')).toBe('en-US');
    expect(text()).toContain('limit for today');
    document.documentElement.removeAttribute('lang');
  });

  it('takes the site font from the body without a target', async () => {
    document.body.style.fontFamily = 'Canary';
    await mount(fakeServer());
    expect(host().style.getPropertyValue('--oa-font')).toBe('Canary');
    document.body.removeAttribute('style');
  });

  it('cannot approve what it cannot show, and can decline it', async () => {
    const server = fakeServer();
    server.on('POST runs', () => sse([started, asks('')]));
    await opened(server, signedIn);
    await say('refund me');
    expect(button('Approve')!.hasAttribute('disabled')).toBe(true);
    expect(button('Decline')!.hasAttribute('disabled')).toBe(false);
    expect($('.preview')!.children).toHaveLength(0);
  });

  it('mutes only the tool line of an approval', async () => {
    const server = fakeServer();
    server.on('POST runs', () => sse([started, asks('shop · refund\nitems: a, +3 more not shown\n+2 more not shown')]));
    await opened(server, signedIn);
    await say('refund me');
    const plain = [...root().querySelectorAll('.preview .plain')];
    expect(plain.map(el => [el.textContent!.trim(), el.classList.contains('tool-name')])).toEqual([['shop · refund', true], ['+2 more not shown', false]]);
    expect($('.preview dd')!.textContent!.trim()).toBe('a, +3 more not shown');
  });

  it('clears an unsent draft on an anonymous logout before any session', async () => {
    await opened();
    await type('private');
    await made[0]!.logout();
    await settle();
    expect(draft()).toBe('');
  });

  it('hides the draft while the visitor is unknown, and keeps it through Try again', async () => {
    const server = fakeServer();
    await opened(server, signedIn);
    await say('first');
    server.on('POST runs', () => refusal(401, 'GEN002'));
    server.on('GET session', () => refusal(500, 'GEN900'));
    await say('unsent');
    expect($('textarea')).toBeNull();
    await click('Try again');
    expect(draft()).toBe('unsent');
  });

  it('gives the text back to the composer when Try again meets another run', async () => {
    const server = fakeServer();
    server.on('POST runs', offlineError);
    server.on('POST runs', () => refusal(409, 'THR003', { meta: { run: 'run9' } }));
    await opened(server);
    await say('mine');
    await click('Try again');
    expect(draft()).toBe('mine');
  });
});

describe('instances and targets', () => {
  it('knows one element by any selector, and warns about another widget there', async () => {
    document.body.innerHTML = '<div id="a" class="b"></div>';
    const server = fakeServer();
    const warn = vi.spyOn(console, 'warn').mockImplementation(() => {});
    const first = await mount(server, { target: '#a' });
    expect(await mount(server, { target: '.b' })).toBe(first);
    expect(warn).not.toHaveBeenCalled();
    expect(await mount(server, { target: document.querySelector('#a')!, widget: 'wg2' })).toBe(first);
    expect(warn).toHaveBeenCalledOnce();
    warn.mockRestore();
  });

  it('destroys an instance whose element left the page', async () => {
    document.body.innerHTML = '<div id="a"></div><div id="b"></div>';
    const server = fakeServer();
    await mount(server, { target: document.querySelector('#a')! });
    document.querySelector('#a')!.remove();
    await mount(server, { target: '#b' });
    expect((window as any).__oagentWidgets.size).toBe(1);
  });

  it.each(['#missing', ':::'])('adds no listener when the target %s does not resolve', async (target) => {
    const error = vi.spyOn(console, 'error').mockImplementation(() => {});
    const added = vi.spyOn(window, 'addEventListener');
    await mount(fakeServer(), { target });
    expect(added).not.toHaveBeenCalled();
    expect(error).toHaveBeenCalledOnce();
    expect(host()).toBeNull();
    added.mockRestore();
    error.mockRestore();
  });
});

describe('inside the loader’s frame', () => {
  it('reports what it shows, and takes the viewport from the page outside', async () => {
    const frame = vi.fn();
    const widget = await mount(fakeServer(), { frame });
    expect(frame).toHaveBeenLastCalledWith({ state: 'launcher', layout: 'bubble', side: 'right', edge: 20, radius: 16, width: expect.any(Number) });
    expect($('.oa')!.classList.contains('framed')).toBe(true);
    widget.open();
    await settle();
    expect(frame).toHaveBeenLastCalledWith(expect.objectContaining({ state: 'panel' }));
    expect($('.oa')!.classList.contains('narrow')).toBe(false);
    (widget as Widget & { viewport: (width: number) => void }).viewport(390);
    await settle();
    expect($('.oa')!.classList.contains('narrow')).toBe(true);
    widget.hide();
    await settle();
    expect(frame).toHaveBeenLastCalledWith(expect.objectContaining({ state: 'hidden' }));
  });
});

describe('a page whose ticket ends', () => {
  const renew = (edit: Record<string, unknown> = {}) => ({ draft: undefined as { text: string, signed: boolean, identity?: string } | undefined, due: vi.fn(() => false), now: () => false, lapsed: () => false, ...edit });

  it('shows the draft kept over a reload', async () => {
    await mount(fakeServer(), { layout: 'page', renew: renew({ draft: { text: 'half a question', signed: false } }) });
    expect($<HTMLTextAreaElement>('textarea')!.value).toBe('half a question');
  });

  it('keeps the message for the fresh page instead of sending it', async () => {
    const server = fakeServer();
    const due = vi.fn(() => true);
    await mount(server, { layout: 'page', renew: renew({ due }) });
    await type('hi');
    await click('Send');
    expect(due).toHaveBeenCalledWith(expect.objectContaining({ text: 'hi' }));
    expect(server.to('POST runs')).toHaveLength(0);
    expect($<HTMLTextAreaElement>('textarea')!.value).toBe('hi');
  });

  it('looks for it while idle, and never during a reply', async () => {
    vi.useFakeTimers({ shouldAdvanceTime: true });
    const server = fakeServer();
    const due = vi.fn((_: unknown) => false);
    await mount(server, { layout: 'page', renew: renew({ due }) });
    await type('draft');
    await vi.advanceTimersByTimeAsync(60_000);
    expect(due).toHaveBeenLastCalledWith(expect.objectContaining({ text: 'draft' }));
    server.on('POST runs', () => new Promise<Response>(() => {}));
    await click('Send');
    due.mockClear();
    await vi.advanceTimersByTimeAsync(30_000);
    document.dispatchEvent(new Event('visibilitychange'));
    expect(due).not.toHaveBeenCalled();
  });

  it('never sends a lapsed ticket, so the visitor is not taken for revoked', async () => {
    const server = fakeServer();
    const storage = memoryStorage();
    storage.setItem('oagent:widget:wg1:visitor', 'keep-me');
    await mount(server, { layout: 'page', storage, ticket: 'wet_old', renew: renew({ lapsed: () => true }) });
    await type('hi');
    await click('Send');
    expect(server.to('POST sessions')).toHaveLength(0);
    expect(storage.getItem('oagent:widget:wg1:visitor')).toBe('keep-me');
  });
});

describe('the frame report', () => {
  it.each([
    ['open: true', { open: true }],
    ['a container', { layout: 'container' as const }],
    ['a page', { layout: 'page' as const }],
  ])('is sent for %s, which never changes after the start', async (_, options) => {
    const frame = vi.fn();
    await mount(fakeServer(), { ...options, frame });
    expect(frame).toHaveBeenLastCalledWith(expect.objectContaining({ state: 'panel' }));
  });
});

describe('a page whose ticket is due', () => {
  const renewal = () => ({ due: vi.fn((_: unknown) => false), now: () => false, lapsed: () => false });
  const look = () => document.dispatchEvent(new Event('visibilitychange'));

  it('is not reloaded while offline', async () => {
    const renew = renewal();
    await mount(fakeServer(), { layout: 'page', renew });
    events.dispatchEvent(new Event('offline'));
    look();
    expect(renew.due).not.toHaveBeenCalled();
    events.dispatchEvent(new Event('online'));
    look();
    expect(renew.due).toHaveBeenCalledExactlyOnceWith(expect.objectContaining({ text: '' }));
  });

  it('keeps a text that failed to send as the draft', async () => {
    const server = fakeServer();
    server.on('POST runs', offlineError);
    const renew = renewal();
    await mount(server, { layout: 'page', renew });
    await say('my long question');
    renew.due.mockClear();
    look();
    expect(renew.due).toHaveBeenCalledExactlyOnceWith(expect.objectContaining({ text: 'my long question' }));
  });
});

describe('history with repeated ids', () => {
  it('shows every message', async () => {
    const server = fakeServer();
    const storage = memoryStorage();
    await mount(server, { layout: 'page', storage });
    await say('one');
    made.splice(0).forEach(widget => widget.destroy());
    server.always('GET messages', () => json({ messages: ['First', 'Second'].map(content => ({ message: { id: 'v_a', role: 'assistant', content } })), next_after: 0 }));
    await mount(server, { layout: 'page', storage });
    expect(text()).toContain('First');
    expect(text()).toContain('Second');
  });
});

describe('a chat that stops being available', () => {
  it('stays open with the messages and the draft, and sends nothing', async () => {
    const server = fakeServer();
    await mount(server, { layout: 'page' });
    await say('one');
    server.off();
    await say('two');
    expect(text()).toContain('This chat isn’t available right now.');
    expect(text()).toContain('one');
    expect($<HTMLTextAreaElement>('textarea')!.value).toBe('two');
    expect(button('Send')!.hasAttribute('disabled')).toBe(true);
    expect(button('New chat')).toBeUndefined();
  });

  it('takes the whole widget away once the panel is closed', async () => {
    const server = fakeServer();
    await mount(server);
    await click('Open chat: Assistant');
    server.off();
    await say('two');
    expect($('.panel')).not.toBeNull();
    await click('Close chat');
    expect($('.panel')).toBeNull();
    expect($('.launcher')).toBeNull();
  });
});

describe('an ended chat with nothing to show', () => {
  it('does not offer to read it', async () => {
    const server = fakeServer();
    const storage = memoryStorage();
    await mount(server, { layout: 'page', storage });
    await say('one');
    made.splice(0).forEach(widget => widget.destroy());
    server.always('POST sessions', () => json({ token: token({ a: 'anon' }), expires_in: 900, epoch: 1, identity: 'anon-id' }));
    await mount(server, { layout: 'page', storage });
    expect(text()).toContain('This chat has ended');
    expect(text()).not.toContain('You can still read it');
    expect(button('Start a new chat')).toBeTruthy();
  });
});

describe('an approval’s time left', () => {
  const at = (ms: number) => ({ ...finished, outcome: { type: 'interrupt', interrupts: [{ id: 'v_i1', message: 'a: 1', expiresAt: new Date(Date.now() + ms).toISOString() }] } });

  it.each([
    [90_000, 'Expires in 2 minutes.'],
    [3_600_000 + 1000, 'Expires in 1 hour.'],
    [86_400_000 - 1000, 'Expires in 23 hours.'],
    [86_400_000 + 1000, 'Expires in 1 day.'],
    [3 * 86_400_000 - 1000, 'Expires in 2 days.'],
  ])('reads %i ms as %s', async (ms, words) => {
    const server = fakeServer();
    server.on('POST runs', () => sse([started, at(ms)]));
    await mount(server, { layout: 'page', getToken: async () => token() });
    await say('refund');
    expect(text()).toContain(words);
  });
});

describe('a declined call', () => {
  it('says who declined it', async () => {
    const server = fakeServer();
    server.on('POST runs', () => sse([
      started,
      { type: 'TOOL_CALL_START', toolCallId: 'v_t', toolCallName: 'Refunding' },
      { type: 'TOOL_CALL_RESULT', toolCallId: 'v_t', messageId: 'v_r', content: JSON.stringify({ state: 'declined', label: '' }) },
      finished,
    ]));
    await mount(server, { layout: 'page' });
    await say('refund');
    expect(text()).toContain('You declined this');
  });
});

describe('a container layout with no target', () => {
  it('covers the frame it is in, where the page around it gave the size', async () => {
    await mount(fakeServer(), { layout: 'container', frame: vi.fn() });
    expect(host().hasAttribute('data-inline')).toBe(false);
  });

  it('keeps its place in a page of its own', async () => {
    await mount(fakeServer(), { layout: 'container' });
    expect(host().hasAttribute('data-inline')).toBe(true);
  });
});

describe('a signed visitor who signs out without logout, with the widget off', () => {
  it('has nothing left on screen', async () => {
    const server = fakeServer();
    const getToken = vi.fn(async () => token());
    await mount(server, { layout: 'page', getToken });
    await say('my secret question');
    server.off();
    getToken.mockRejectedValue(new Error('signed out'));
    await say('another secret');
    expect(text()).toContain('This chat isn’t available right now.');
    expect(text()).not.toContain('secret');
    expect(text()).not.toContain('Hello');
    expect($('textarea')).toBeNull();
  });
});

describe('a widget that is off when the page loads', () => {
  it('shows the notice without a greeting', async () => {
    const server = fakeServer();
    server.off();
    await mount(server, { layout: 'container' });
    expect(text()).toContain('This chat isn’t available right now.');
    expect(text()).not.toContain('Hi, how can we help?');
  });
});

describe('a draft kept over a reload, by writer', () => {
  const page = (draft: object) => ({ draft: { text: 'mine', ...draft } as never, due: () => false, now: () => false, lapsed: () => false });
  const value = () => $<HTMLTextAreaElement>('textarea')?.value;
  const asA = async () => token({ a: 'a' } as never);

  it.each([
    ['the same signed visitor', { signed: true, identity: 'alice' }, 'alice', 'mine'],
    ['another signed visitor', { signed: true, identity: 'alice' }, 'bob', ''],
    ['a signed draft with no name', { signed: true }, 'alice', ''],
    ['an anonymous draft at a signed page', { signed: false }, 'alice', ''],
  ])('for %s shows the right text', async (_, draft, visitor, shown) => {
    const server = fakeServer();
    server.always('GET session', () => json({ epoch: 1, identity: visitor }));
    await mount(server, { layout: 'page', getToken: asA, renew: page(draft) });
    await vi.waitFor(() => expect(value()).toBe(shown));
  });

  it('drops a signed draft at an anonymous page', async () => {
    await mount(fakeServer(), { layout: 'page', renew: page({ signed: true, identity: 'alice' }) });
    await vi.waitFor(() => expect(value()).toBe(''));
  });
});

describe('a logo that cannot load', () => {
  const images = () => [...root().querySelectorAll<HTMLImageElement>('img')];
  const fallback = () => root().querySelectorAll('.launcher svg, .mark svg').length;

  it.each(['launcher', 'mark'])('gives way to the message icon in the %s, until the address changes', async (place) => {
    const server = fakeServer();
    const logo = (url: string) => server.always('GET config', () => json({ enabled: true, anonymous: true, config: { logo_url: url } }));
    logo('https://a.example/gone.png');
    const widget = await mount(server, { open: place === 'mark' });
    images()[0]!.dispatchEvent(new Event('error'));
    await settle();
    expect(images()).toEqual([]);
    expect(fallback()).toBe(1);
    logo('https://a.example/new.png');
    await widget.logout();
    await settle();
    expect(images().map(image => image.getAttribute('src'))).toEqual(['https://a.example/new.png']);
  });
});

describe('the frame after a logo cannot load', () => {
  it('is measured again', async () => {
    const server = fakeServer();
    server.always('GET config', () => json({ enabled: true, anonymous: true, config: { logo_url: 'https://a.example/gone.png', launcher_text: 'Help' } }));
    const frame = vi.fn();
    await mount(server, { frame });
    frame.mockClear();
    $('img')!.dispatchEvent(new Event('error'));
    await settle();
    expect(frame).toHaveBeenCalledOnce();
  });
});
