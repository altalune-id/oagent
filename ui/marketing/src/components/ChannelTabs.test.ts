import type { ChannelId } from '../mocks/heroFrames';
import { mount } from '@vue/test-utils';
import { describe, expect, it } from 'vite-plus/test';
import ChannelTabs from './ChannelTabs.vue';

const tabs: { id: ChannelId, label: string }[] = [
  { id: 'whatsapp', label: 'WhatsApp' },
  { id: 'app', label: 'Your app' },
  { id: 'try', label: 'Try it' },
];

function make(active: ChannelId = 'whatsapp', ready = true) {
  return mount(ChannelTabs, { props: { tabs, active, ready, label: 'Channels', idBase: 'hero', panelId: 'hero-panel' }, attachTo: document.body });
}

describe('ChannelTabs', () => {
  it('is a labeled tablist of three tabs with a single tab stop', () => {
    const w = make('app');
    const list = w.find('[role="tablist"]');
    expect(list.attributes('aria-label')).toBe('Channels');
    const all = w.findAll('[role="tab"]');
    expect(all).toHaveLength(3);
    expect(all.map(t => t.attributes('id'))).toEqual(['hero-whatsapp', 'hero-app', 'hero-try']);
    expect(all.map(t => t.attributes('tabindex'))).toEqual(['-1', '0', '-1']);
    expect(all.map(t => t.attributes('aria-selected'))).toEqual(['false', 'true', 'false']);
    for (const tab of all) {
      expect(tab.attributes('aria-controls')).toBe('hero-panel');
      expect(tab.attributes('type')).toBe('button');
    }
    expect(all[1]!.classes()).toContain('tab-active');
    w.unmount();
  });

  it('shows no active tab before it is ready but keeps aria-selected', () => {
    const w = make('whatsapp', false);
    expect(w.find('.tab-active').exists()).toBe(false);
    expect(w.findAll('[role="tab"]')[0]!.attributes('aria-selected')).toBe('true');
    w.unmount();
  });

  it('wraps ArrowRight from the last tab to the first and focuses it', async () => {
    const w = make('try');
    const all = w.findAll('[role="tab"]');
    (all[2]!.element as HTMLElement).focus();
    await all[2]!.trigger('keydown', { key: 'ArrowRight' });
    expect(w.emitted('pick')).toEqual([['try'], ['whatsapp']]);
    expect(document.activeElement).toBe(all[0]!.element);
    w.unmount();
  });

  it('jumps with Home and End and ignores other keys', async () => {
    const w = make('app');
    const all = w.findAll('[role="tab"]');
    (all[1]!.element as HTMLElement).focus();
    await all[1]!.trigger('keydown', { key: 'End' });
    await all[1]!.trigger('keydown', { key: 'Home' });
    await all[1]!.trigger('keydown', { key: 'Enter' });
    expect(w.emitted('pick')).toEqual([['app'], ['try'], ['whatsapp']]);
    w.unmount();
  });

  it('picks on click', async () => {
    const w = make();
    await w.findAll('[role="tab"]')[1]!.trigger('click');
    expect(w.emitted('pick')).toEqual([['app']]);
    w.unmount();
  });

  it('holds the shown tab when focus enters the tablist', async () => {
    const w = make('app');
    await w.find('[role="tablist"]').trigger('focusin');
    expect(w.emitted('pick')).toEqual([['app']]);
    w.unmount();
  });

  it('does not hold when the pointer only passes over the tabs', async () => {
    const w = make('app');
    await w.find('[role="tablist"]').trigger('pointerenter');
    expect(w.emitted('pick')).toBeUndefined();
    w.unmount();
  });
});
