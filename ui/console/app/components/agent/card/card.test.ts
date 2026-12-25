import type { CardConfig } from '~/components/agent/configure/agentConfig';
import { describe, expect, it } from 'vitest';
import { bindCard, cardIssues, listValues } from './card';

const booking = `{"booking":{"hotel":"Grand <b>Hotel</b>","check_in":"2027-01-04","status":"confirmed",
"total":1234567890123.45,"currency":"IDR","nights":3,"secret":"do-not-send","url":"https://booking.example.com/b/1?x=2"}}`;

const field = (label: string, path: string, kind = 'text', currency = '', currencyPath = '') => ({ label, path, kind, currency, currencyPath });
const card = (over: Partial<CardConfig> = {}): CardConfig => ({ layout: 'detail', title: '', titlePath: '', rows: '', rowName: '', empty: '', fields: [field('v', '/v')], actions: [], ...over });
function detail() {
  return card({
    titlePath: '/booking/hotel',
    fields: [field('Check-in', '/booking/check_in', 'date'), field('Status', '/booking/status', 'badge'), field('Total', '/booking/total', 'money', '', '/booking/currency'), field('Nights', '/booking/nights', 'number')],
    actions: [{ label: 'View', path: '/booking/url', hosts: ['booking.example.com'] }],
  });
}

describe('bindCard', () => {
  it('shows only mapped values, as written', () => {
    const got = bindCard(detail(), booking)!;
    expect(got.title).toBe('Grand <b>Hotel</b>');
    expect(got.fields.map(f => [f.label, f.value, f.currency])).toEqual([['Check-in', '2027-01-04', ''], ['Status', 'confirmed', ''], ['Total', '1234567890123.45', 'IDR'], ['Nights', '3', '']]);
    expect(got.links).toEqual([{ label: 'View', url: 'https://booking.example.com/b/1?x=2', host: 'booking.example.com' }]);
    expect(JSON.stringify(got)).not.toContain('do-not-send');
  });

  it('caps the rows of a list and a table', () => {
    const rows = Array.from({ length: 23 }, (_, i) => ({ name: `room ${i}`, price: '10.50', hidden: 'x' }));
    const list = card({ layout: 'list', title: 'Rooms', rows: '/rooms', rowName: '/name', empty: 'No rooms', fields: [field('Price', '/price', 'money', 'USD')] });
    const got = bindCard(list, JSON.stringify({ rooms: rows }))!;
    expect(got.rows).toHaveLength(20);
    expect(got.more).toBe(3);
    expect(got.rows[0]!.name).toBe('room 0');
    expect(got.rows[0]!.fields[0]!.value).toBe('10.50');
    expect(bindCard({ ...list, layout: 'table', rowName: '' }, JSON.stringify({ rooms: rows }))!.columns).toEqual(['Price']);
    expect(bindCard(list, '{"rooms":[]}')!.empty).toBe('No rooms');
    expect(bindCard(card({ layout: 'list', fields: list.fields }), '[{"price":1}]')!.rows).toHaveLength(1);
  });

  const list = card({ layout: 'list', rows: '/r', title: 'R', empty: 'none' });
  it.each([
    ['prose', card(), 'v is a'],
    ['trailing data', card(), '{"v":"a"} {}'],
    ['scalar', card(), '"a"'],
    ['no field has one', card({ title: 'A title alone is nothing' }), '{"w":"a"}'],
    ['rows not an array', list, '{"r":{}}'],
    ['rows missing', list, '{}'],
    ['no cell has one', list, '{"r":[{},{"v":null}]}'],
    ['nothing to say', card({ layout: 'list' }), '[]'],
    ['oversize', card(), `{"v":"a","pad":"${'x'.repeat(64 * 1024)}"}`],
    ['unknown layout', card({ layout: 'chart' }), '{"v":"a"}'],
    ['unknown kind', card({ fields: [field('v', '/v', 'html')] }), '{"v":"a"}'],
  ])('shows no card: %s', (_, tpl, sample) => {
    expect(bindCard(tpl, sample)).toBeNull();
  });

  const money = field('m', '/v', 'money', '', '/c');
  it.each([
    ['missing', field('v', '/v'), '{"k":"yes"}'],
    ['null', field('v', '/v'), '{"k":"yes","v":null}'],
    ['object as text', field('v', '/v'), '{"k":"yes","v":{"secret":1}}'],
    ['text as number', field('v', '/v', 'number'), '{"k":"yes","v":"ten"}'],
    ['bad date', field('v', '/v', 'date'), '{"k":"yes","v":"soon"}'],
    ['a day the month has not', field('v', '/v', 'date'), '{"k":"yes","v":"2027-02-30"}'],
    ['only control chars', field('v', '/v'), '{"k":"yes","v":"\\u0000\\u202e"}'],
    ['money without currency', money, '{"k":"yes","v":1}'],
    ['bad currency', money, '{"k":"yes","v":1,"c":"rupiah"}'],
    ['exponent number', field('v', '/v', 'number'), '{"k":"yes","v":1e3}'],
    ['exponent text', field('v', '/v'), '{"k":"yes","v":1E3}'],
  ])('leaves out a value that does not fit: %s', (_, bad, sample) => {
    const got = bindCard(card({ titlePath: '/nope', fields: [bad, field('kept', '/k')] }), sample)!;
    expect(got.title).toBe('');
    expect(got.fields.map(f => [f.label, f.value])).toEqual([['kept', 'yes']]);
  });

  it('keeps a detail card that has only a title from the result, or only a link', () => {
    const linked = card({ actions: [{ label: 'Open', path: '/u', hosts: ['a.example.com'] }] });
    expect(bindCard(card({ titlePath: '/t' }), '{"t":"R-1"}')).toMatchObject({ title: 'R-1', fields: [] });
    expect(bindCard(linked, '{"u":"https://a.example.com/1"}')!.links).toHaveLength(1);
  });

  it('gives no card for an empty list without a text of its own', () => {
    expect(bindCard(card({ layout: 'list' }), '[]')).toBeNull();
  });

  it('keeps the empty cells of a row', () => {
    const got = bindCard(card({ layout: 'table', rowName: '/n', fields: [field('id', '/id'), field('tracking', '/t')] }), '[{"n":"a","id":1,"t":"T1"},{"id":2},null]')!;
    expect(got.rows).toHaveLength(3);
    expect(got.rows[1]!.fields.map(f => f.value)).toEqual(['2', '']);
    expect(got.rows[2]!.fields).toHaveLength(2);
  });

  const linked = card({ actions: [{ label: 'Open', path: '/u', hosts: ['a.example.com'] }] });
  const links = (u: string) => bindCard(linked, JSON.stringify({ v: 'x', u }))!.links.length;

  it.each(['https://a.example.com/p', 'https://A.Example.com', 'https://a.example.com:443/p'])('offers the link %s', (u) => {
    expect(links(u)).toBe(1);
  });

  it.each([
    'http://a.example.com',
    'javascript:alert(1)',
    'data:text/html,x',
    '//a.example.com/p',
    '/p',
    '',
    'https://evil.com/a.example.com',
    'https://a.example.com.evil.com',
    'https://a.example.com@evil.com',
    'https://user:pw@a.example.com',
    'https://a.example.com:8443',
    'https://evil.com\\@a.example.com',
    'https://a.example.com\n.evil.com',
    'https://evil.com#@a.example.com',
    'https:a.example.com',
  ])('leaves out the link %j, not the card', (u) => {
    expect(links(u)).toBe(0);
  });

  it('cuts a long value', () => {
    const got = bindCard(card({ fields: [field('v', '/a~1b/0')] }), JSON.stringify({ 'a/b': ['é'.repeat(500)] }))!;
    expect([...got.fields[0]!.value]).toHaveLength(200);
    expect(got.fields[0]!.value.endsWith('…')).toBe(true);
  });
});

describe('cardIssues', () => {
  it('has nothing against a good card', () => {
    expect(cardIssues(detail())).toEqual({});
  });

  it.each([
    ['titlePath', { titlePath: 'booking' }],
    ['fields', { fields: [] }],
    ['fields[0].label', { fields: [field(' ', '/v')] }],
    ['fields[0].path', { fields: [field('v', '/a~2')] }],
    ['fields[0].kind', { fields: [field('v', '/v', 'html')] }],
    ['fields[0].currency', { fields: [field('v', '/v', 'money')] }],
    ['fields[0].currency', { fields: [field('v', '/v', 'money', 'rp')] }],
    ['fields[0].currencyPath', { fields: [field('v', '/v', 'money', '', 'c')] }],
    ['actions', { actions: Array.from({ length: 3 }).fill({ label: 'a', path: '/u', hosts: ['a.example.com'] }) as CardConfig['actions'] }],
    ['actions[0].label', { actions: [{ label: '', path: '/u', hosts: ['a.example.com'] }] }],
    ['actions[0].path', { actions: [{ label: 'a', path: '', hosts: ['a.example.com'] }] }],
    ['actions[0].hosts', { actions: [{ label: 'a', path: '/u', hosts: [] }] }],
    ['actions[0].hosts', { actions: [{ label: 'a', path: '/u', hosts: ['https://a.example.com/'] }] }],
    ['rows', { layout: 'list', rows: 'r' }],
    ['rowName', { layout: 'list', rowName: 'n' }],
  ])('names %s', (at, over) => {
    expect(Object.keys(cardIssues(card(over)))).toContain(at);
  });
});

describe('listValues', () => {
  it('names every value of a sample with an example, and the arrays rows can come from', () => {
    const got = listValues('{"order":{"id":"R-1","a/b":2},"lines":[{"sku":"m1","qty":1}]}', '/lines');
    expect(got.values.map(v => [v.name, v.path, v.example])).toEqual([['order › id', '/order/id', 'R-1'], ['order › a/b', '/order/a~1b', '2'], ['lines › 1 › sku', '/lines/0/sku', 'm1'], ['lines › 1 › qty', '/lines/0/qty', '1']]);
    expect(got.arrays.map(a => a.path)).toEqual(['/lines']);
    expect(got.rowValues.map(v => [v.name, v.path])).toEqual([['sku', '/sku'], ['qty', '/qty']]);
  });

  it('offers a result that is itself an array as the rows', () => {
    const got = listValues('[{"sku":"m1"}]', '');
    expect(got.arrays.map(a => a.path)).toEqual(['']);
    expect(got.rowValues.map(v => v.path)).toEqual(['/sku']);
  });

  it('says a sample over the server\'s limit is too big', () => {
    expect(listValues(`{"v":"${'x'.repeat(64 * 1024)}"}`, '')).toMatchObject({ readable: false, tooBig: true });
    expect(listValues('nope', '').tooBig).toBe(false);
  });

  it('says a sample that is not one object or array is not readable', () => {
    expect(listValues('nope', '').readable).toBe(false);
    expect(listValues('"a"', '').readable).toBe(false);
  });
});
