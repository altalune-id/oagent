// @vitest-environment happy-dom
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest';

import { start } from './loader';

const oagent = 'https://oagent.example/base';
const scripts = 'https://scripts.example.com/oagent/widget/v1';
const global = window as unknown as { oagentWidget?: any };
const stops: (() => void)[] = [];

function tag(attributes: Record<string, string> = {}, src = `${oagent}/widget/v1/loader.js`): HTMLScriptElement {
  const script = document.createElement('script');
  script.setAttribute('type', 'text/plain');
  script.dataset.src = src;
  Object.defineProperty(script, 'src', { value: src });
  for (const [name, value] of Object.entries(attributes)) {
    script.setAttribute(name, value);
  }
  return script;
}

// NOTE: a template keeps the added script from being loaded, so each test says how loading went.
let held: HTMLTemplateElement;
const bundleTag = () => held.content.querySelector<HTMLScriptElement>('script[data-oagent-bundle]');
const frame = () => document.querySelector('iframe');

function bundle() {
  const handle = { open: vi.fn(), close: vi.fn(), hide: vi.fn(), newThread: vi.fn(), setConfig: vi.fn(), logout: vi.fn(async () => true), destroy: vi.fn(), on: vi.fn(() => () => {}) };
  const init = vi.fn(() => handle);
  global.oagentWidget = { init };
  bundleTag()!.dispatchEvent(new Event('load'));
  return { handle, init };
}

beforeEach(() => {
  // NOTE: the frame's page is never fetched; the test plays it.
  Object.assign((window as unknown as { happyDOM: { settings: object } }).happyDOM.settings, { handleDisabledFileLoadingAsSuccess: true });
  document.documentElement.innerHTML = '<head></head><body><main>page</main><div id="chat"></div></body>';
  delete global.oagentWidget;
  held = document.createElement('template');
  vi.spyOn(document.head, 'append').mockImplementation(element => held.content.append(element as Node));
  vi.spyOn(console, 'error').mockImplementation(() => {});
  Object.defineProperty(window, 'innerWidth', { configurable: true, value: 1200 });
});

afterEach(() => {
  stops.splice(0).forEach(stop => stop());
  vi.restoreAllMocks();
  vi.useRealTimers();
});

describe('the loader', () => {
  it('stops with a message when it cannot tell where it came from', () => {
    start(null);
    expect(global.oagentWidget).toBeUndefined();
    expect(console.error).toHaveBeenCalledWith(expect.stringContaining('data-manual'));
  });

  it('starts the chat its tag names, from its own origin and path', () => {
    start(tag({ 'data-key': 'wg1' }));
    expect(bundleTag()!.src).toBe(`${oagent}/widget/v1/inline.js?v=__INLINE_VERSION__`);
    const { init } = bundle();
    expect(init).toHaveBeenCalledExactlyOnceWith(expect.objectContaining({ widget: 'wg1', baseUrl: oagent }));
  });

  it('passes the tag’s target on', () => {
    start(tag({ 'data-key': 'wg1', 'data-target': '#chat' }));
    expect(bundle().init).toHaveBeenCalledWith(expect.objectContaining({ target: '#chat' }));
  });

  it('waits for the page with data-manual, and queues what is called before the bundle', async () => {
    start(tag({ 'data-key': 'wg1', 'data-manual': '' }));
    expect(bundleTag()).toBeNull();
    const getToken = async () => 'wst_a';
    const widget = global.oagentWidget.init({ getToken });
    const signin = vi.fn();
    const off = widget.on('signin', signin);
    widget.open();
    const gone = widget.logout();
    const { init, handle } = bundle();
    expect(init).toHaveBeenCalledExactlyOnceWith(expect.objectContaining({ widget: 'wg1', baseUrl: oagent, getToken }));
    expect(handle.on).toHaveBeenCalledWith('signin', signin);
    expect(handle.open).toHaveBeenCalledOnce();
    await expect(gone).resolves.toBe(true);
    off();
    widget.close();
    expect(handle.close).toHaveBeenCalledOnce();
  });

  it('says why and fires error when the bundle does not load', async () => {
    start(tag({ 'data-key': 'wg1', 'data-manual': '' }));
    const widget = global.oagentWidget.init();
    const error = vi.fn();
    widget.on('error', error);
    const gone = widget.logout();
    bundleTag()!.dispatchEvent(new Event('error'));
    expect(error).toHaveBeenCalledWith({ status: 'unavailable' });
    expect(console.error).toHaveBeenCalledWith(`oagent widget: ${oagent}/widget/v1/inline.js did not load, so the chat is not shown.`);
    await expect(gone).resolves.toBe(false);
  });

  it('loads the bundle from its own folder when data-api names another host', () => {
    start(tag({ 'data-key': 'wg1', 'data-api': oagent }, `${scripts}/loader.js`));
    expect(bundleTag()!.src).toBe(`${scripts}/inline.js?v=__INLINE_VERSION__`);
    expect(bundle().init).toHaveBeenCalledWith(expect.objectContaining({ baseUrl: oagent }));
  });

  it('keeps its own folder with data-manual, and names it when the bundle does not load', () => {
    start(tag({ 'data-key': 'wg1', 'data-api': oagent, 'data-manual': '' }, `${scripts}/loader.js?site=1`));
    expect(bundleTag()).toBeNull();
    global.oagentWidget.init();
    expect(bundleTag()!.src).toBe(`${scripts}/inline.js?v=__INLINE_VERSION__`);
    bundleTag()!.dispatchEvent(new Event('error'));
    expect(console.error).toHaveBeenCalledWith(`oagent widget: ${scripts}/inline.js did not load, so the chat is not shown.`);
  });

  it('refuses an element a page passes off as its script', () => {
    const image = document.createElement('img');
    image.name = 'currentScript';
    image.src = 'https://evil.example/x.png';
    image.dataset.key = 'wg1';
    start(image as unknown as HTMLScriptElement);
    expect(bundleTag()).toBeNull();
    expect(global.oagentWidget).toBeUndefined();
    expect(console.error).toHaveBeenCalledWith(expect.stringContaining('cannot tell where it was loaded from'));
  });

  it('is not replaced by a second tag, which still starts its own chat', () => {
    start(tag({ 'data-key': 'wg1' }));
    const first = global.oagentWidget;
    start(tag({ 'data-key': 'wg2', 'data-target': '#chat' }));
    expect(global.oagentWidget).toBe(first);
    expect(held.content.querySelectorAll('script[data-oagent-bundle]')).toHaveLength(1);
    const { init } = bundle();
    expect(init.mock.calls.map(call => (call as any)[0].widget)).toEqual(['wg1', 'wg2']);
    expect(global.oagentWidget).toBe(first);
  });

  it.each([
    ['https://cdn.example/x', 'https://cdn.example/x'],
    ['https://cdn.example/x/', 'https://cdn.example/x'],
    ['http://localhost:8080', 'http://localhost:8080'],
    ['http://127.0.0.1:8080', 'http://127.0.0.1:8080'],
  ])('takes data-api %s as the server', (api, want) => {
    start(tag({ 'data-key': 'wg1', 'data-api': api }));
    expect(bundle().init).toHaveBeenCalledWith(expect.objectContaining({ baseUrl: want }));
  });

  it.each(['http://evil.example', 'javascript:alert(1)', 'nonsense', 'http://localhost.evil.example'])('refuses data-api %s', (api) => {
    start(tag({ 'data-key': 'wg1', 'data-api': api }));
    expect(bundleTag()).toBeNull();
    expect(console.error).toHaveBeenCalledWith(expect.stringContaining('data-api'));
  });

  it('takes the failure path, not a loop, when the bundle loads but sets nothing up', async () => {
    start(tag({ 'data-key': 'wg1', 'data-manual': '' }));
    const widget = global.oagentWidget.init();
    const error = vi.fn();
    widget.on('error', error);
    const gone = widget.logout();
    bundleTag()!.dispatchEvent(new Event('load'));
    expect(error).toHaveBeenCalledWith({ status: 'unavailable' });
    await expect(gone).resolves.toBe(false);
  });

  it('works with a bundle one release older that lacks a method', () => {
    start(tag({ 'data-key': 'wg1', 'data-manual': '' }));
    const widget = global.oagentWidget.init();
    widget.hide();
    global.oagentWidget = { init: () => ({ open: () => {} }) };
    bundleTag()!.dispatchEvent(new Event('load'));
    expect(() => widget.newThread()).not.toThrow();
  });
});

describe('the iframe form', () => {
  const origin = 'https://oagent.example';
  const sent: any[] = [];

  function open(attributes: Record<string, string> = {}, options?: Record<string, unknown>) {
    sent.length = 0;
    start(tag({ 'data-key': 'wg1', 'data-form': 'iframe', ...attributes, ...(options ? { 'data-manual': '' } : {}) }));
    const widget = options ? global.oagentWidget.init(options) : undefined;
    const element = frame()!;
    const child = { postMessage: vi.fn((data: unknown, target: string) => sent.push({ data, target })) };
    Object.defineProperty(element, 'contentWindow', { configurable: true, value: child });
    stops.push(() => widget?.destroy());
    element.dispatchEvent(new Event('load'));
    const hear = (data: Record<string, unknown>, from: { source?: unknown, origin?: string } = {}) => {
      window.dispatchEvent(new MessageEvent('message', { data: { oagent: 1, ...data }, origin: from.origin ?? origin, source: (from.source ?? child) as Window }));
    };
    return { element, child, hear, widget };
  }

  it('frames the embed page and speaks only to its origin', () => {
    const { element } = open();
    expect(element.src).toBe(`${oagent}/embed/wg1#loader`);
    expect(bundleTag()).toBeNull();
    expect(element.title).not.toBe('');
    expect(element.style.visibility).toBe('hidden');
    expect(sent).toHaveLength(1);
    expect(sent[0]).toMatchObject({ target: origin, data: { oagent: 1, type: 'init', options: { signed: false } } });
  });

  it('shows the frame once it answers, sized for what it shows', () => {
    const { element, hear } = open();
    hear({ type: 'ready' });
    hear({ type: 'frame', state: 'launcher', layout: 'bubble', side: 'left', edge: 24, radius: 16, width: 140 });
    expect(element.style.visibility).toBe('visible');
    expect(element.style.width).toBe('140px');
    expect(element.style.height).toBe('56px');
    expect(element.style.left).toBe('24px');
    expect(element.style.bottom).toBe('24px');
    hear({ type: 'frame', state: 'panel', layout: 'bubble', side: 'right', edge: 20, radius: 12, width: 0 });
    expect(element.style.width).toBe('384px');
    expect(element.style.maxWidth).toBe('calc(100vw - 40px)');
    expect(element.style.right).toBe('20px');
    expect(element.style.borderRadius).toBe('12px');
    hear({ type: 'frame', state: 'hidden', layout: 'bubble', side: 'right', edge: 20, radius: 12, width: 0 });
    expect(element.style.visibility).toBe('hidden');
  });

  it('covers a phone and keeps the page behind out of reach', () => {
    Object.defineProperty(window, 'innerWidth', { configurable: true, value: 390 });
    const { element, hear } = open();
    hear({ type: 'ready' });
    hear({ type: 'frame', state: 'panel', layout: 'bubble', side: 'right', edge: 20, radius: 12, width: 0 });
    expect(element.style.width).toBe('100%');
    expect(document.querySelector('main')!.hasAttribute('inert')).toBe(true);
    hear({ type: 'frame', state: 'launcher', layout: 'bubble', side: 'right', edge: 20, radius: 12, width: 56 });
    expect(document.querySelector('main')!.hasAttribute('inert')).toBe(false);
  });

  it('fills its target', () => {
    const { element, hear } = open({ 'data-target': '#chat' });
    expect(element.parentElement!.id).toBe('chat');
    hear({ type: 'frame', state: 'panel', layout: 'container', side: 'right', edge: 20, radius: 12, width: 0 });
    expect(element.style.position).toBe('static');
    expect(element.style.height).toBe('100%');
  });

  it.each([
    ['another window on the server’s origin, such as an opener or a sibling frame', { source: {} }],
    ['the frame’s window on another origin', { origin: 'https://evil.example' }],
  ])('ignores %s', async (_, from) => {
    const getToken = vi.fn(async () => 'wst_secret');
    const { element, hear } = open({}, { getToken });
    hear({ type: 'ready' }, from);
    hear({ type: 'token-request', id: 1 }, from);
    await Promise.resolve();
    expect(getToken).not.toHaveBeenCalled();
    expect(element.style.visibility).toBe('hidden');
    expect(sent).toHaveLength(1);
  });

  it('answers the frame’s request for a token to its origin only', async () => {
    const getToken = vi.fn(async () => 'wst_secret');
    const { hear } = open({}, { getToken });
    expect(sent[0].data.options.signed).toBe(true);
    expect(JSON.stringify(sent[0])).not.toContain('wst_');
    hear({ type: 'token-request', id: 7 });
    await vi.waitFor(() => expect(sent).toHaveLength(2));
    expect(sent[1]).toEqual({ target: origin, data: { oagent: 1, type: 'token', id: 7, token: 'wst_secret' } });
  });

  it('answers with no token when the page’s getToken fails, and says nothing of why', async () => {
    const { hear } = open({}, { getToken: async () => Promise.reject(new Error('wst_leak')) });
    hear({ type: 'token-request', id: 1 });
    await vi.waitFor(() => expect(sent).toHaveLength(2));
    expect(sent[1].data).toEqual({ oagent: 1, type: 'token', id: 1 });
  });

  it('passes calls, listeners and results through', async () => {
    const { hear, widget } = open({}, {});
    const signin = vi.fn();
    widget.on('signin', signin);
    widget.open();
    expect(sent.map(message => message.data.type)).toEqual(['init']);
    hear({ type: 'ready' });
    expect(sent.slice(1).map(message => [message.data.method, ...message.data.args])).toEqual([['on', 'signin'], ['open']]);
    hear({ type: 'event', name: 'signin', detail: {} });
    hear({ type: 'news' });
    expect(signin).toHaveBeenCalledOnce();
    const gone = widget.logout();
    hear({ type: 'result', id: sent.at(-1).data.id, value: true });
    await expect(gone).resolves.toBe(true);
  });

  it('sends the init again when the page reloads itself, keeping the panel open', () => {
    const { element, hear } = open();
    hear({ type: 'ready' });
    hear({ type: 'frame', state: 'panel', layout: 'bubble', side: 'right', edge: 20, radius: 12, width: 0 });
    element.dispatchEvent(new Event('load'));
    expect(sent.at(-1).data).toMatchObject({ type: 'init', options: { open: true } });
  });

  it('says so, and leaves no blank frame, when the embed page does not answer', () => {
    vi.useFakeTimers();
    const { widget } = open({}, {});
    const error = vi.fn();
    widget.on('error', error);
    vi.advanceTimersByTime(10_000);
    expect(frame()).toBeNull();
    expect(error).toHaveBeenCalledWith({ status: 'unavailable' });
    expect(console.error).toHaveBeenCalledWith(`oagent widget: ${oagent}/embed did not answer. Check that data-api, or the loader's address without it, names a server that serves /embed (its embed host, if it has one), and that this site is in the widget's allowed sites.`);
  });

  it('waits for the frame’s page to load before it times the answer', () => {
    vi.useFakeTimers();
    start(tag({ 'data-key': 'wg1', 'data-form': 'iframe', 'data-manual': '' }));
    const error = vi.fn();
    const widget = global.oagentWidget.init();
    widget.on('error', error);
    stops.push(() => widget.destroy());
    vi.advanceTimersByTime(30_000);
    expect(frame()).not.toBeNull();
    frame()!.dispatchEvent(new Event('load'));
    vi.advanceTimersByTime(9_999);
    expect(error).not.toHaveBeenCalled();
    vi.advanceTimersByTime(1);
    expect(error).toHaveBeenCalledOnce();
  });

  it('gives up on a page that never loads', () => {
    vi.useFakeTimers();
    start(tag({ 'data-key': 'wg1', 'data-form': 'iframe', 'data-manual': '' }));
    global.oagentWidget.init();
    vi.advanceTimersByTime(60_000);
    expect(frame()).toBeNull();
  });

  it('times the answer again when the page reloads itself', () => {
    vi.useFakeTimers();
    const { element, hear } = open();
    hear({ type: 'ready' });
    vi.advanceTimersByTime(60_000);
    element.dispatchEvent(new Event('load'));
    vi.advanceTimersByTime(10_000);
    expect(frame()).toBeNull();
  });

  it('stays hidden over a reload of its page', () => {
    const { element, hear, widget } = open({}, {});
    hear({ type: 'ready' });
    widget.hide();
    sent.length = 0;
    element.dispatchEvent(new Event('load'));
    hear({ type: 'ready' });
    expect(sent.map(message => message.data.method ?? message.data.type)).toEqual(['init', 'hide']);
    widget.open();
    sent.length = 0;
    element.dispatchEvent(new Event('load'));
    hear({ type: 'ready' });
    expect(sent.map(message => message.data.method ?? message.data.type)).toEqual(['init']);
  });

  it('starts again after a page swap took its frame and kept the body', () => {
    start(tag({ 'data-key': 'wg1', 'data-form': 'iframe', 'data-manual': '' }));
    const first = global.oagentWidget.init();
    document.body.innerHTML = '<main>next page</main>';
    const second = global.oagentWidget.init();
    stops.push(() => second.destroy());
    expect(second).not.toBe(first);
    expect(document.querySelectorAll('iframe')).toHaveLength(1);
  });

  it('is one frame for each element, and destroy takes it away', () => {
    start(tag({ 'data-key': 'wg1', 'data-form': 'iframe', 'data-manual': '' }));
    const first = global.oagentWidget.init();
    expect(global.oagentWidget.init()).toBe(first);
    expect(document.querySelectorAll('iframe')).toHaveLength(1);
    first.destroy();
    expect(frame()).toBeNull();
    expect(global.oagentWidget.init()).not.toBe(first);
    stops.push(() => global.oagentWidget.init().destroy());
  });
});
