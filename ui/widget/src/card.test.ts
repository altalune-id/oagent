import type { Item } from './transcript';
import { describe, expect, it } from 'vitest';
import { formatValue, readCard } from './card';
import { createChat } from './chat';
import { content, detail, snapshot } from './testing/cards';
import { fakeServer, finished, json, memoryStorage, reply, sse, started } from './testing/server';
import { applyEvent, historyItems } from './transcript';

function call(id: string) {
  return [
    { type: 'TOOL_CALL_START', toolCallId: id, toolCallName: 'Looking up' },
    { type: 'TOOL_CALL_RESULT', toolCallId: id, content: '{"state":"done","label":"Found"}' },
  ];
}
function run(events: { type: string }[], items: Item[] = []) {
  events.forEach(event => applyEvent(items, event, 'en-US'));
  return items;
}
const kinds = (items: readonly { kind: Item['kind'] }[]) => items.map(item => item.kind);
const titles = (items: Item[]) => items.flatMap(item => (item.kind === 'card' ? [item.card.data?.title] : []));

describe('cards in the transcript', () => {
  it('puts a card under its call, the same from the stream and from history', () => {
    const live = run([...call('v_c1'), snapshot(content(detail('A-1'))), { type: 'TEXT_MESSAGE_START', messageId: 'v_m' }]);
    const past = historyItems([
      { id: 'v_a', role: 'assistant', toolCalls: [{ id: 'v_c1', function: { name: 'Looking up' } }] },
      { id: 'v_t', role: 'tool', toolCallId: 'v_c1', content: '{"state":"done","label":"Found"}', card: content(detail('A-1')) },
    ], 'en-US');

    expect(kinds(live)).toEqual(['tool', 'card', 'message']);
    expect(past).toEqual(live.slice(0, 2));
  });

  it('keeps each card under its own call, and replaces one sent again', () => {
    const items = run([
      ...call('v_c1'),
      ...call('v_c2'),
      snapshot(content(detail('first'))),
      snapshot(content(detail('second'), { call: 'v_c2' }), 'v_c2'),
      snapshot(content(detail('again'))),
    ]);

    expect(kinds(items)).toEqual(['tool', 'card', 'tool', 'card']);
    expect(titles(items)).toEqual(['again', 'second']);
  });

  it('leaves an earlier turn alone when an id comes again', () => {
    const items = run([...call('v_c1'), snapshot(content(detail('old')))]);
    items.push({ kind: 'message', id: 'u2', role: 'user', text: 'again' });

    run([snapshot(content(detail('new')))], items);

    expect(titles(items)).toEqual(['old', 'new']);
    expect(kinds(items)).toEqual(['tool', 'card', 'message', 'card']);
  });

  it('ignores another activity, and content with nothing to show', () => {
    expect(run([{ ...snapshot(content(detail('x'))), activityType: 'other' } as never])).toEqual([]);
    expect(run([snapshot({ toolCallId: 'v_c1' })])).toEqual([]);
  });
});

describe('readCard', () => {
  it.each([
    ['catalog', content(detail('x'), { catalogId: 'urn:other' })],
    ['version', content(detail('x'), { version: '2.0' })],
    ['component', content({ component: 'ChartCard' })],
    ['shape', { fallback: 'Order: A-1', a2ui_operations: 'no' }],
  ])('falls back to the plain text for an unknown %s', (_, body) => {
    expect(readCard(body)).toEqual({ fallback: 'Order: A-1' });
  });

  it('keeps only https links and takes the host from the link itself', () => {
    const card = readCard(content({ component: 'DetailCard', actions: [
      { kind: 'link', label: 'Good', url: 'https://shop.example/o/1', host: 'bank.example' },
      { kind: 'link', label: 'Script', url: 'javascript:alert(1)' },
      { kind: 'link', label: 'Mail', url: 'mailto:a@shop.example' },
      { kind: 'link', label: 'Plain', url: 'http://shop.example' },
      { kind: 'link', label: 'Login', url: 'https://a:b@shop.example' },
    ] }));

    expect(card?.data?.links).toEqual([{ label: 'Good', url: 'https://shop.example/o/1', host: 'shop.example' }]);
  });
});

describe('formatValue', () => {
  const value = (kind: string, raw: string, currency?: string) => ({ label: 'v', kind, value: raw, currency });
  const spaces = (s: string) => s.replace(/\s/g, ' ');

  it.each([
    ['en-US', value('number', '1234567.50'), '1,234,567.50'],
    ['id-ID', value('number', '1234567.50'), '1.234.567,50'],
    ['en-US', value('money', '12.5', 'USD'), '$12.50'],
    ['en-US', value('money', '1.2345', 'USD'), '$1.2345'],
    ['id-ID', value('money', '25000', 'IDR'), 'Rp 25.000'],
    ['en-US', value('date', '2026-03-01'), 'Mar 1, 2026'],
    ['en-US', value('text', '007'), '007'],
    ['en-US', value('number', 'soon'), 'soon'],
    ['en-US', value('date', 'soon'), 'soon'],
  ])('%s writes %o', (locale, given, want) => {
    expect(spaces(formatValue(given, locale))).toBe(want);
  });

  it('writes nothing for an empty cell, its currency included', () => {
    expect(formatValue(value('money', '', 'IDR'), 'en-US')).toBe('');
  });

  it('shows a number too long to be safe as it was sent', () => {
    expect(formatValue(value('number', '9007199254740993'), 'en-US')).toBe('9007199254740993');
    expect(formatValue(value('money', '1234567890.123456789', 'IDR'), 'id-ID')).toBe('IDR 1234567890.123456789');
  });

  it('writes a time in the visitor\'s time zone', () => {
    const at = '2026-03-01T23:30:00Z';
    const want = new Intl.DateTimeFormat('en-US', { dateStyle: 'medium', timeStyle: 'short' }).format(new Date(at));

    expect(formatValue(value('date', at), 'en-US')).toBe(want);
  });
});

describe('cards in a chat', () => {
  it('draws the card of a live reply, and the same one after a reload', async () => {
    const server = fakeServer();
    const toolResult = { type: 'TOOL_CALL_RESULT', toolCallId: 'v_c1', content: '{"state":"done","label":""}' };
    server.on('POST runs', () => sse([started, call('v_c1')[0]!, toolResult, snapshot(content(detail('A-1'))), ...reply('Here it is'), finished]));
    const storage = memoryStorage();
    const options = { widget: 'wg1', baseUrl: 'https://api.example/', fetch: server.fetch, storage };
    const first = createChat(options);
    await first.start();
    await first.send('my order');

    expect(kinds(first.state.items)).toEqual(['message', 'tool', 'card', 'message']);

    server.on('GET messages', () => json({ messages: [
      { seq: 1, message: { id: 'u1', role: 'user', content: 'my order' } },
      { seq: 2, message: { id: 'v_a', role: 'assistant', toolCalls: [{ id: 'v_c1', function: { name: '' } }] } },
      { seq: 3, message: { id: 'v_t', role: 'tool', toolCallId: 'v_c1', content: '{"state":"done","label":""}', card: content(detail('A-1')) } },
    ] }));
    const second = createChat(options);
    await second.start();

    expect(second.state.items.find(item => item.kind === 'card')).toEqual(first.state.items.find(item => item.kind === 'card'));
  });
});
