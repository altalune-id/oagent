// @vitest-environment happy-dom
import { mount } from '@vue/test-utils';
import { createPinia, setActivePinia } from 'pinia';
import { beforeEach, describe, expect, it } from 'vitest';
import WidgetCap from './WidgetCap.vue';

const cap = (modelValue: string, optional: boolean) => mount(WidgetCap, { props: { modelValue, optional, costLimitCents: 3, configureLink: '/c', resets: '07:00' } });

beforeEach(() => setActivePinia(createPinia()));

describe('widget daily cap', () => {
  it('asks for no number where the server has one to give', () => {
    const w = cap('', true);
    expect(w.text()).toContain('widget.cap_hint_optional');
    expect(w.text()).toContain('widget.cost_per_reply');
    expect(w.text()).not.toContain('widget.cost_per_day');
  });

  it('shows the cost of a typed cap on create, and asks for one in the settings', () => {
    expect(cap('100', true).text()).toContain('widget.cost_per_day');
    expect(cap('', false).text()).toContain('widget.cost_per_day_unset');
  });
});
