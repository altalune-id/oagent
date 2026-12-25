import type { Item } from '../transcript';
// @vitest-environment happy-dom
import { mount } from '@vue/test-utils';
import { describe, expect, it } from 'vitest';
import { readCard } from '../card';
import { content, snapshot } from '../testing/cards';
import { applyEvent, historyItems } from '../transcript';
import CardView from './CardView.vue';

const show = (component: object, locale = 'en-US') => mount(CardView, { props: { card: readCard(content(component))!, locale } });
const cell = (label: string, value: string, kind = 'text') => ({ label, kind, value });

describe('card view', () => {
  it('is a labelled group for a detail card, with values as text only', () => {
    const view = show({ component: 'DetailCard', title: 'Order', fields: [cell('Note', '<img src=x> **bold**')] });

    expect(view.get('[role="group"]').attributes('aria-label')).toBe('Order');
    expect(view.get('dt').text()).toBe('Note');
    expect(view.get('dd').text()).toBe('<img src=x> **bold**');
    expect(view.find('img').exists()).toBe(false);
    expect(view.find('strong').exists()).toBe(false);
    expect(view.find('button').exists()).toBe(false);
  });

  it('lists rows with their names and leaves empty cells out', () => {
    const view = show({ component: 'ListCard', title: 'Orders', rows: [{ name: 'A-1', fields: [cell('State', 'sent'), cell('Tracking', '')] }], more: 3 });

    expect(view.findAll('li')).toHaveLength(1);
    expect(view.findAll('dt').map(dt => dt.text())).toEqual(['State']);
    expect(view.text()).toContain('A-1');
    expect(view.text()).toContain('3 more not shown');
  });

  it('is a real table with headers, its empty cells kept', () => {
    const view = show({
      component: 'TableCard',
      title: 'Orders',
      columns: ['State', 'Total'],
      rows: [{ name: 'A-1', fields: [cell('State', ''), cell('Total', '2', 'number')] }],
    });

    expect(view.get('caption').text()).toBe('Orders');
    expect(view.findAll('thead th[scope="col"]').map(th => th.text())).toEqual(['Item', 'State', 'Total']);
    expect(view.get('tbody th[scope="row"]').text()).toBe('A-1');
    expect(view.findAll('tbody td').map(td => td.text())).toEqual(['', '2']);
    expect(view.get('.scroll').attributes('tabindex')).toBe('0');
  });

  it('has no name column when no row has a name', () => {
    const view = show({ component: 'TableCard', columns: ['State'], rows: [{ fields: [cell('State', 'sent')] }] });

    expect(view.findAll('th').map(th => th.text())).toEqual(['State']);
  });

  it('says when a list is empty, in the visitor\'s language', () => {
    expect(show({ component: 'ListCard', empty: 'No orders yet' }).text()).toBe('No orders yet');
    expect(show({ component: 'TableCard', rows: [] }).text()).toBe('Nothing to show');
    expect(show({ component: 'TableCard', rows: [] }, 'id-ID').text()).toBe('Tidak ada data');
    expect(show({ component: 'ListCard', rows: [{ fields: [cell('a', 'b')] }], more: 2 }, 'id-ID').text()).toContain('2 lainnya tidak ditampilkan');
  });

  it('opens a link in a new tab and shows its host', () => {
    const view = show({ component: 'DetailCard', actions: [{ kind: 'link', label: 'Track', url: 'https://shop.example/t' }] });
    const link = view.get('a');

    expect(link.attributes()).toMatchObject({ href: 'https://shop.example/t', target: '_blank', rel: 'noopener noreferrer' });
    expect(link.text()).toContain('shop.example');
  });

  it('shows the fallback of an unknown card as plain text', () => {
    const view = mount(CardView, { props: { card: { fallback: 'a: <b>1</b>\nc: 2' }, locale: 'en-US' } });

    expect(view.text()).toBe('a: <b>1</b>\nc: 2');
    expect(view.find('b').exists()).toBe(false);
  });

  it('draws a detail card that has only a title, with no empty list', () => {
    const view = show({ component: 'DetailCard', title: 'Order A-1' });

    expect(view.text()).toBe('Order A-1');
    expect(view.find('dl').exists()).toBe(false);
    expect(view.find('table').exists()).toBe(false);
  });

  it('leaves an empty money cell empty, from the stream and from history', () => {
    const body = content({
      component: 'TableCard',
      columns: ['Price'],
      rows: [{ fields: [{ label: 'Price', kind: 'money', value: '', currency: 'IDR' }] }],
    });
    const live: Item[] = [];
    applyEvent(live, snapshot(body), 'en-US');
    const past = historyItems([{ id: 'v_t', role: 'tool', toolCallId: 'v_c1', content: '{"state":"done"}', card: body }], 'en-US');

    for (const items of [live, past]) {
      const item = items.find(entry => entry.kind === 'card');
      expect(mount(CardView, { props: { card: item!.kind === 'card' ? item!.card : { fallback: '' }, locale: 'en-US' } }).get('td').text()).toBe('');
    }
  });

  it.each([
    ['DetailCard', { fields: [cell('State', 'sent', 'badge')] }],
    ['ListCard', { rows: [{ fields: [cell('State', 'sent', 'badge')] }] }],
    ['TableCard', { columns: ['State'], rows: [{ fields: [cell('State', 'sent', 'badge')] }] }],
  ])('draws a badge value in a %s', (component, body) => {
    expect(show({ component, ...body }).findAll('.tag').map(tag => tag.text())).toEqual(['sent']);
  });

  it('draws nothing for an empty badge', () => {
    const view = show({ component: 'TableCard', columns: ['State'], rows: [{ fields: [cell('State', '', 'badge')] }] });

    expect(view.find('.tag').exists()).toBe(false);
  });
});
