// @vitest-environment happy-dom
import { mount } from '@vue/test-utils';
import { describe, expect, it } from 'vitest';
import AssumeModal from './AssumeModal.vue';

const labels = { title: 'Acme · audited on both sides', body: 'You are about to view a customer organization.', reason: 'Reason', required: 'required', cancel: 'Cancel', submit: 'Enter organization' };

describe('assumeModal', () => {
  it('shows the copy, a required reason, Cancel and Enter organization, and no write-mode checkbox', () => {
    const w = mount(AssumeModal, { props: { open: true, reason: '', labels } });
    expect(w.get('h2').text()).toBe('Acme · audited on both sides');
    expect(w.text()).toContain('You are about to view a customer organization.');
    expect(w.get('label').text()).toContain('Reason');
    expect(w.find('input[type="checkbox"]').exists()).toBe(false);
    const buttons = w.findAll('button').map(b => b.text());
    expect(buttons).toEqual(expect.arrayContaining(['Cancel', 'Enter organization']));
  });

  it('binds the reason, submits, cancels and shows the field error', async () => {
    const w = mount(AssumeModal, { props: { 'open': true, 'reason': '', labels, 'reasonError': 'This field is required', 'onUpdate:reason': (v: string) => w.setProps({ reason: v }) } });
    await w.get('textarea').setValue('ticket 42');
    expect(w.emitted('update:reason')?.at(-1)).toEqual(['ticket 42']);
    expect(w.text()).toContain('This field is required');
    expect(w.get('textarea').attributes('aria-invalid')).toBe('true');
    await w.get('form').trigger('submit');
    expect(w.emitted('submit')).toHaveLength(1);
    await w.findAll('button').find(b => b.text() === 'Cancel')!.trigger('click');
    expect(w.emitted('close')).toHaveLength(1);
  });

  it('caps the reason at 500 characters with a counter, and keeps Enter enabled so a blank reason shows its error', async () => {
    const w = mount(AssumeModal, { props: { open: true, reason: 'ticket 42', labels } });
    expect(w.get('textarea').attributes('maxlength')).toBe('500');
    expect(w.get('[data-testid=reason-count]').text()).toBe('9/500');
    await w.setProps({ reason: '' });
    expect(w.findAll('button').find(b => b.text() === 'Enter organization')!.attributes('disabled')).toBeUndefined();
    await w.setProps({ busy: true });
    expect(w.findAll('button').find(b => b.text() === 'Enter organization')!.attributes('disabled')).toBeDefined();
  });
});
