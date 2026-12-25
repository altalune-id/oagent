// @vitest-environment happy-dom
import type { EmbedEnv } from './embed';

import { afterEach, describe, expect, it, vi } from 'vitest';
import { startEmbed } from './embed';

const shop = 'https://shop.example';

function page(edit: Partial<EmbedEnv> & { hash?: string, ttl?: string } = {}) {
  const element = document.createElement('div');
  Object.assign(element.dataset, { widget: 'wg1', ticket: 'wet_t', base: '/base', origins: `${shop} http://localhost:5000`, ttl: edit.ttl ?? '43200' });
  const sent: { data: any, target: string }[] = [];
  const parent = { postMessage: vi.fn((data: unknown, target: string) => sent.push({ data, target })) };
  const events = new EventTarget();
  const listeners = new Map<string, (detail: Record<string, unknown>) => void>();
  const widget = {
    open: vi.fn(),
    close: vi.fn(),
    hide: vi.fn(),
    newThread: vi.fn(),
    setConfig: vi.fn(),
    logout: vi.fn(async () => true),
    destroy: vi.fn(),
    viewport: vi.fn(),
    on: vi.fn((name: string, listener: (detail: Record<string, unknown>) => void) => {
      listeners.set(name, listener);
      return () => {};
    }),
  };
  const init = vi.fn((_: any) => widget);
  const reload = vi.fn();
  let time = 0;
  const env: EmbedEnv = { parent, events, hash: edit.hash ?? '#loader', origin: 'https://chat.example', init, reload, now: () => time, storage: sessionStorage, ...edit };
  startEmbed(element, env);
  const hear = (data: Record<string, unknown>, from: { source?: unknown, origin?: string } = {}) => {
    events.dispatchEvent(new MessageEvent('message', { data: { oagent: 1, ...data }, origin: from.origin ?? shop, source: (from.source ?? parent) as Window }));
  };
  return { element, sent, parent, init, widget, listeners, reload, hear, env, pass: (ms: number) => (time += ms) };
}

const hello = { type: 'init', viewport: 1200, options: { signed: false, open: true, locale: 'id-ID', storage: 'x', baseUrl: 'https://evil.example', ticket: 'x' } };

afterEach(() => sessionStorage.clear());

describe('the embed page on its own', () => {
  it.each([['', {}], ['#loader', {}]])('is a whole anonymous page when not framed by the loader (%s)', (hash) => {
    const lone: any = {};
    const { init, sent } = page(hash === '#loader' ? { parent: undefined, hash } : { ...lone, hash });
    expect(init).toHaveBeenCalledExactlyOnceWith(expect.objectContaining({ widget: 'wg1', baseUrl: 'https://chat.example/base', ticket: 'wet_t', layout: 'page' }));
    expect(init.mock.calls[0]![0].getToken).toBeUndefined();
    expect(sent).toHaveLength(0);
  });
});

describe('the embed page under the loader', () => {
  it.each([
    ['an unlisted parent', { origin: 'https://evil.example' }],
    ['a null origin', { origin: 'null' }],
    ['an opener or a sibling frame on a listed origin', { source: {} }],
  ])('ignores %s', (_, from) => {
    const { init, sent, hear } = page();
    hear(hello, from);
    expect(init).not.toHaveBeenCalled();
    expect(sent).toHaveLength(0);
  });

  it('starts on the parent’s word, taking only the look from it, and answers that origin', () => {
    const { init, sent, hear, widget } = page();
    hear(hello);
    const options = init.mock.calls[0]![0];
    expect(options).toMatchObject({ widget: 'wg1', baseUrl: 'https://chat.example/base', ticket: 'wet_t', open: true, locale: 'id-ID' });
    expect(options.storage).toBeUndefined();
    expect(sent[0]).toEqual({ target: shop, data: { oagent: 1, type: 'ready' } });
    expect(widget.viewport).toHaveBeenCalledWith(1200);
    hear(hello, { origin: 'http://localhost:5000' });
    hear(hello);
    expect(init).toHaveBeenCalledOnce();
    options.frame({ state: 'launcher', width: 56 });
    expect(sent.at(-1)).toEqual({ target: shop, data: { oagent: 1, type: 'frame', state: 'launcher', width: 56 } });
  });

  it('keeps to the origin that started it', () => {
    const { hear, widget, sent } = page();
    hear(hello);
    hear({ type: 'call', method: 'open', args: [] }, { origin: 'http://localhost:5000' });
    expect(widget.open).not.toHaveBeenCalled();
    expect(sent.every(message => message.target === shop)).toBe(true);
  });

  it('runs calls, forwards events and returns results', async () => {
    const { hear, widget, sent, listeners } = page();
    hear(hello);
    hear({ type: 'call', method: 'on', args: ['message'] });
    listeners.get('message')!({ text: 'hi' });
    expect(sent.at(-1)!.data).toEqual({ oagent: 1, type: 'event', name: 'message', detail: { text: 'hi' } });
    hear({ type: 'call', method: 'open', args: [] });
    expect(widget.open).toHaveBeenCalledOnce();
    hear({ type: 'call', method: 'logout', id: 3, args: [] });
    await vi.waitFor(() => expect(sent.at(-1)!.data).toEqual({ oagent: 1, type: 'result', id: 3, value: true }));
    hear({ type: 'viewport', viewport: 390 });
    expect(widget.viewport).toHaveBeenLastCalledWith(390);
    for (const method of ['__proto__', 'viewport', 'constructor', 'fly']) {
      expect(() => hear({ type: 'call', method, args: [] })).not.toThrow();
    }
    expect(widget.viewport).toHaveBeenCalledTimes(2);
  });

  it('asks the parent for a token and takes its answer', async () => {
    const { hear, init, sent } = page();
    hear({ ...hello, options: { signed: true } });
    const { getToken } = init.mock.calls[0]![0];
    const got = getToken();
    const { id } = sent.at(-1)!.data;
    expect(sent.at(-1)).toEqual({ target: shop, data: { oagent: 1, type: 'token-request', id } });
    hear({ type: 'token', id, token: 'wst_x' }, { origin: 'https://evil.example' });
    hear({ type: 'token', id, token: 'wst_right' });
    await expect(got).resolves.toBe('wst_right');
  });
});

describe('a ticket near its end', () => {
  it('reloads once, keeping the draft for the fresh page', () => {
    const first = page({ hash: '' });
    const { renew } = first.init.mock.calls[0]![0];
    expect(renew.due({ text: 'typed', signed: false })).toBe(false);
    first.pass(11 * 3600_000 + 1);
    expect(renew.due({ text: 'typed', signed: false })).toBe(true);
    expect(first.reload).toHaveBeenCalledOnce();
    expect(renew.lapsed()).toBe(false);
    first.pass(3600_000);
    expect(renew.lapsed()).toBe(true);
    const second = page({ hash: '' });
    expect(second.init.mock.calls[0]![0].renew.draft).toEqual({ text: 'typed', signed: false });
    expect(second.init.mock.calls[0]![0].renew.due({ text: '', signed: false })).toBe(false);
    expect(page({ hash: '' }).init.mock.calls[0]![0].renew.draft).toBeUndefined();
  });

  it('reloads with blocked storage too', () => {
    const storage = { getItem: () => {
      throw new Error('blocked');
    }, setItem: () => {
      throw new Error('blocked');
    }, removeItem: () => {} } as unknown as Storage;
    const { init, reload, pass } = page({ hash: '', storage });
    pass(12 * 3600_000);
    init.mock.calls[0]![0].renew.due({ text: 'typed', signed: false });
    expect(reload).toHaveBeenCalledOnce();
  });
});

describe('a ticket the server refused', () => {
  it('reloads at once, but not again from the page it just made', () => {
    const first = page({ hash: '' });
    expect(first.init.mock.calls[0]![0].renew.now({ text: 'typed', signed: false })).toBe(true);
    expect(first.reload).toHaveBeenCalledOnce();
    const second = page({ hash: '' });
    const { renew } = second.init.mock.calls[0]![0];
    expect(renew.draft).toEqual({ text: 'typed', signed: false });
    expect(renew.now('again')).toBe(false);
    expect(second.reload).not.toHaveBeenCalled();
    second.pass(60_000);
    expect(renew.now('later')).toBe(true);
  });

  it('does not reload where it cannot remember that it did', () => {
    const storage = { getItem: () => null, setItem: () => {
      throw new Error('blocked');
    }, removeItem: () => {} } as unknown as Storage;
    const { init, reload } = page({ hash: '', storage });
    expect(init.mock.calls[0]![0].renew.now({ text: 'typed', signed: false })).toBe(false);
    expect(reload).not.toHaveBeenCalled();
  });
});

describe('the ticket', () => {
  it('leaves the page before anything else runs', () => {
    let seen: string | null | undefined;
    const storage = { getItem: () => {
      seen ??= document.querySelector('#t')?.getAttribute('data-ticket') ?? 'gone';
      return null;
    }, setItem: () => {}, removeItem: () => {} } as unknown as Storage;
    const element = document.createElement('div');
    element.id = 't';
    element.dataset.ticket = 'wet_t';
    element.dataset.widget = 'wg1';
    document.body.append(element);
    const init = vi.fn((_: any) => ({ on: () => () => {}, viewport: () => {}, open: () => {} }) as never);
    startEmbed(element, { parent: undefined, events: new EventTarget(), hash: '', origin: 'https://chat.example', init, reload: () => {}, now: () => 0, storage });
    expect(seen).toBe('gone');
    expect(element.hasAttribute('data-ticket')).toBe(false);
    expect(init.mock.calls[0]![0].ticket).toBe('wet_t');
    element.remove();
  });
});

describe('the Start a new chat button where storage is blocked', () => {
  it('reloads for the click, and still not on its own', () => {
    const storage = { getItem: () => null, setItem: () => {
      throw new Error('blocked');
    }, removeItem: () => {} } as unknown as Storage;
    const { init, reload } = page({ hash: '', storage });
    const { renew } = init.mock.calls[0]![0];
    expect(renew.now({ text: 'typed', signed: false })).toBe(false);
    expect(renew.now({ text: 'typed', signed: false }, true)).toBe(true);
    expect(reload).toHaveBeenCalledOnce();
  });
});
