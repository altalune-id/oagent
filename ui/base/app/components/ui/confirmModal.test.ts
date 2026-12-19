// @vitest-environment happy-dom
import { mount } from '@vue/test-utils';
import { describe, expect, it, vi } from 'vitest';
import { ref } from 'vue';
import ConfirmModal from './ConfirmModal.vue';

function handle() {
  return {
    target: ref<unknown>(null),
    busy: ref(false),
    error: ref<{ message: string } | null>(null),
    cancel: vi.fn(),
    confirm: vi.fn(async () => true),
  };
}

const props = { title: 'Revoke this token?', body: 'Anything using cli stops working.', confirmLabel: 'Revoke', cancelLabel: 'Cancel' };

describe('confirmModal', () => {
  it('opens only while the handle has a target, titled and with its body', async () => {
    const h = handle();
    const w = mount(ConfirmModal, { props: { ...props, handle: h }, attachTo: document.body });
    expect(w.get('dialog').element.open).toBe(false);
    h.target.value = { id: 'K9tWq4ZbN2xLm7VcR5pHs' };
    await w.vm.$nextTick();
    const dialog = w.get('dialog');
    expect(dialog.element.open).toBe(true);
    expect(document.getElementById(dialog.attributes('aria-labelledby')!)?.textContent?.trim()).toBe('Revoke this token?');
    expect(dialog.text()).toContain('Anything using cli stops working.');
    w.unmount();
  });

  it('draws the confirm button in the asked variant, error by default', async () => {
    const h = handle();
    h.target.value = { id: 'x' };
    const w = mount(ConfirmModal, { props: { ...props, handle: h } });
    expect(w.findAll('button').find(b => b.text() === 'Revoke')!.classes()).toContain('btn-error');
    await w.setProps({ confirmVariant: 'primary' });
    const confirm = w.findAll('button').find(b => b.text() === 'Revoke')!;
    expect(confirm.classes()).toContain('btn-primary');
    expect(confirm.classes()).not.toContain('btn-error');
  });

  it('cancels and confirms through the handle', async () => {
    const h = handle();
    h.target.value = {};
    const w = mount(ConfirmModal, { props: { ...props, handle: h } });
    const [cancel, confirm] = w.findAll('.modal-action button');
    await cancel!.trigger('click');
    await confirm!.trigger('click');
    expect(h.cancel).toHaveBeenCalledTimes(1);
    expect(h.confirm).toHaveBeenCalledTimes(1);
  });

  it('keeps confirm disabled until the caller allows it, for typed confirmations', async () => {
    const h = handle();
    h.target.value = {};
    const w = mount(ConfirmModal, { props: { ...props, handle: h, confirmDisabled: true } });
    const confirm = w.findAll('.modal-action button')[1]!;
    expect(confirm.attributes('disabled')).toBeDefined();
    await w.setProps({ confirmDisabled: false });
    expect(confirm.attributes('disabled')).toBeUndefined();
  });

  it('disables both buttons and shows a hidden spinner while busy, and shows a refusal', async () => {
    const h = handle();
    h.target.value = {};
    const w = mount(ConfirmModal, { props: { ...props, handle: h } });
    expect(w.find('.loading').exists()).toBe(false);
    h.busy.value = true;
    h.error.value = { message: 'Couldn\'t revoke the token.' };
    await w.vm.$nextTick();
    expect(w.findAll('.modal-action button').every(b => b.attributes('disabled') !== undefined)).toBe(true);
    expect(w.get('.modal-action .loading').attributes('aria-hidden')).toBe('true');
    expect(w.get('[role="alert"]').text()).toContain('Couldn\'t revoke the token.');
  });
});
