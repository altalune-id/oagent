// @vitest-environment happy-dom
import type { CardConfig } from '~/components/agent/configure/agentConfig';
import { flushPromises, mount } from '@vue/test-utils';
import { describe, expect, it } from 'vitest';
import CardEditor from './CardEditor.vue';

const sample = '{"hotel":"Grand","total":10,"url":"https://a.example.com/1","lines":[{"sku":"m1","qty":2}]}';
const saved: CardConfig = { layout: 'detail', title: '', titlePath: '/hotel', rows: '', rowName: '', empty: '', fields: [{ label: 'Total', path: '/total', kind: 'number', currency: '', currencyPath: '' }], actions: [] };

function editor(props: Record<string, unknown> = {}) {
  const w = mount(CardEditor, { attachTo: document.body, props: { toolName: 'shop__find', everyone: true, ...props } });
  const get = (id: string) => w.get(`[data-testid="${id}"]`);
  const set = (id: string, value: string) => get(id).setValue(value);
  const apply = () => get('card-apply').trigger('click');
  const applied = () => w.emitted('apply')?.at(-1)?.[0] as CardConfig | undefined;
  return { w, get, set, apply, applied };
}

describe('card editor', () => {
  it('says who sees the card, and that the sample stays in the page', () => {
    expect(editor().w.text()).toContain('card.who_all');
    expect(editor({ everyone: false }).w.text()).toContain('card.who_signed');
    expect(editor().w.text()).toContain('card.sample_hint');
  });

  it('fills a path from a value picked by name, and names the field after it', async () => {
    const { w, set, apply, applied } = editor();
    await set('card-sample', sample);
    await set('field-0-pick', '=/total');
    expect((w.get('[data-testid="field-0-path"]').element as HTMLInputElement).value).toBe('/total');
    expect(w.get('[data-testid="field-0-pick"]').text()).toContain('hotel = Grand');
    await apply();
    expect(applied()!.fields).toEqual([{ label: 'total', path: '/total', kind: 'number', currency: '', currencyPath: '' }]);
  });

  it('keeps a typed path and label', async () => {
    const { set, apply, applied } = editor();
    await set('field-0-label', 'Price');
    await set('field-0-path', '/price');
    await apply();
    expect(applied()!.fields[0]).toMatchObject({ label: 'Price', path: '/price' });
  });

  it('applies nothing while a value is refused, and says where', async () => {
    const { w, set, apply, applied } = editor();
    await set('field-0-path', 'total');
    await apply();
    expect(applied()).toBeUndefined();
    expect(w.text()).toContain('validation.required');
    expect(w.text()).toContain('validation.invalid_format');
  });

  it('keeps only what the layout and the kinds use', async () => {
    const { get, set, apply, applied } = editor({ card: { ...saved, layout: 'list', titlePath: '', rows: '/lines', rowName: '/sku', empty: 'none', fields: [{ label: 'Qty', path: '/qty', kind: 'money', currency: 'IDR', currencyPath: '' }] } });
    await get('layout-detail').setValue(true);
    await set('field-0-kind', 'number');
    await apply();
    expect(applied()).toMatchObject({ layout: 'detail', rows: '', rowName: '', empty: '', fields: [{ kind: 'number', currency: '' }] });
  });

  it('takes a fixed title or one from the result, never both', async () => {
    const { get, set, apply, applied } = editor({ card: saved });
    await get('title-fixed').setValue(true);
    await set('card-title', 'Booking');
    await apply();
    expect(applied()).toMatchObject({ title: 'Booking', titlePath: '' });
  });

  it('reads rows and their values from the sample', async () => {
    const { get, set, apply, applied } = editor();
    await get('layout-table').setValue(true);
    await set('card-sample', sample);
    await set('rows-pick', '=/lines');
    await set('field-0-pick', '=/qty');
    await apply();
    expect(applied()).toMatchObject({ layout: 'table', rows: '/lines', fields: [{ label: 'qty', path: '/qty' }] });
  });

  it('adds up to two links with their websites', async () => {
    const { get, set, apply, applied, w } = editor({ card: saved });
    await get('add-link').trigger('click');
    await get('add-link').trigger('click');
    expect(get('add-link').attributes('disabled')).toBeDefined();
    await get('link-1-remove').trigger('click');
    await set('link-0-label', 'Open');
    await set('link-0-path', '/url');
    await set('link-0-hosts', 'a.example.com, b.example.com');
    await apply();
    expect(applied()!.actions).toEqual([{ label: 'Open', path: '/url', hosts: ['a.example.com', 'b.example.com'] }]);
    expect(w.find('[data-testid="link-1-label"]').exists()).toBe(false);
  });

  it('previews the card from the sample, as visitors will get it', async () => {
    const { w, set } = editor({ card: saved });
    expect(w.find('[data-testid="card-preview"]').exists()).toBe(false);
    await set('card-sample', sample);
    const preview = w.get('[data-testid="card-preview"]').text();
    expect(preview).toContain('Grand');
    expect(preview).toContain('Total');
    expect(preview).not.toContain('m1');
  });

  it('shows a refusal of the server on the part it names', () => {
    const { w } = editor({ card: saved, serverError: { field: 'fields.path', message: 'bad path' } });
    expect(w.get('[data-testid="card-fields"]').text()).toContain('bad path');
  });

  it('closes at once with nothing changed, a sample pasted or not', async () => {
    const { w, set, get } = editor({ card: saved });
    await set('card-sample', sample);
    await get('card-cancel').trigger('click');
    expect(w.emitted('close')).toHaveLength(1);
  });

  it('asks before it drops changes, on the button, Escape and the backdrop', async () => {
    const { w, set, get } = editor({ card: saved });
    await set('field-0-label', 'Sum');
    await get('card-cancel').trigger('click');
    await w.get('dialog').trigger('cancel');
    await w.get('form.modal-backdrop').trigger('submit');
    expect(w.emitted('close')).toBeUndefined();
    expect(w.text()).toContain('card.discard_title');
    await w.findAll('button').find(b => b.text() === 'card.discard')!.trigger('click');
    await flushPromises();
    expect(w.emitted('close')).toHaveLength(1);
  });

  it('says in words that a sample is not JSON, or too big', async () => {
    const { w, set } = editor();
    await set('card-sample', 'order 1');
    expect(w.text()).toContain('card.sample_unreadable');
    await set('card-sample', `{"v":"${'x'.repeat(64 * 1024)}"}`);
    expect(w.text()).toContain('card.sample_too_big');
    expect(w.text()).not.toContain('card.sample_unreadable');
  });

  it('asks for the rows before it offers values of a row', async () => {
    const { w, get, set } = editor();
    await get('layout-list').setValue(true);
    await set('card-sample', sample);
    expect(w.find('[data-testid="field-0-pick"]').exists()).toBe(false);
    expect(get('card-fields').text()).toContain('card.rows_first');
    await set('rows-pick', '=/lines');
    expect(get('field-0-pick').text()).toContain('sku = m1');
    expect(get('field-0-pick').text()).not.toContain('hotel');
  });

  it('shows a card read-only to someone who may not edit', () => {
    const { w, get } = editor({ card: saved, disabled: true });
    expect(w.find('[data-testid="card-apply"]').exists()).toBe(false);
    expect((get('field-0-path').element as HTMLInputElement).disabled).toBe(true);
    expect((get('field-0-label').element as HTMLInputElement).value).toBe('Total');
  });

  it('names the rows of a table in a first column, only when a row has a name', async () => {
    const table: CardConfig = { ...saved, layout: 'table', titlePath: '', rows: '/lines', rowName: '/sku', fields: [{ label: 'Qty', path: '/qty', kind: 'number', currency: '', currencyPath: '' }] };
    const named = editor({ card: table });
    await named.set('card-sample', sample);
    expect(named.w.findAll('[data-testid="card-preview"] th').map(c => c.text())).toEqual(['', 'Qty', 'm1']);
    named.w.unmount();
    const bare = editor({ card: { ...table, rowName: '' } });
    await bare.set('card-sample', sample);
    expect(bare.w.findAll('[data-testid="card-preview"] th').map(c => c.text())).toEqual(['Qty']);
  });

  it('cuts a long example in the picker, so a row of choices stays short', async () => {
    const { get, set } = editor();
    await set('card-sample', `{"note":"${'x'.repeat(150)}"}`);
    expect(get('field-0-pick').text()).toContain(`note = ${'x'.repeat(40)}…`);
    expect(get('field-0-pick').text()).not.toContain('x'.repeat(41));
  });

  it('shows the picker unset for a path the sample lacks', async () => {
    const { get, set } = editor({ card: saved });
    await set('card-sample', '{"other":1}');
    expect((get('field-0-pick').element as HTMLSelectElement).selectedIndex).toBe(0);
  });

  it('takes a currency typed in small letters, as the input shows it', async () => {
    const { w, set, apply, applied } = editor({ card: saved });
    await set('card-sample', sample);
    await set('field-0-kind', 'money');
    await set('field-0-currency', 'usd');
    expect(w.get('[data-testid="card-preview"]').text()).toContain('USD 10');
    await apply();
    expect(applied()!.fields[0]!.currency).toBe('USD');
  });

  it('asks nothing when only the case of a currency was retyped', async () => {
    const money: CardConfig = { ...saved, fields: [{ label: 'Total', path: '/total', kind: 'money', currency: 'USD', currencyPath: '' }] };
    const { w, set, get } = editor({ card: money });
    await set('field-0-currency', 'usd');
    await get('card-cancel').trigger('click');
    expect(w.emitted('close')).toHaveLength(1);
  });

  it('keeps nothing of the sample in what it applies', async () => {
    const { set, apply, applied } = editor({ card: saved });
    await set('card-sample', sample);
    await apply();
    expect(JSON.stringify(applied())).not.toContain('Grand');
    expect(applied()).toEqual(saved);
  });
});
