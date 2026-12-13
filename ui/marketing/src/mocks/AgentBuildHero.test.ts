import type { VueWrapper } from '@vue/test-utils';
import { mount } from '@vue/test-utils';
import { afterEach, beforeEach, describe, expect, it, vi } from 'vite-plus/test';
import { createSSRApp, defineComponent, h, nextTick } from 'vue';
import { renderToString } from 'vue/server-renderer';
import { setReducedMotion } from '../shared/composables/useReducedMotion';
import { FakeIntersectionObserver, installIntersectionObserver } from '../shared/testing/fakes';
import { hydrationWarnings } from '../shared/testing/hydrate';
import AgentBuildHero from './AgentBuildHero.vue';
import { apiJson } from './apiJson';
import { heroCopyEn as copy } from './samples';

const activeTab = (w: VueWrapper) => w.find('.channel-tab.tab-active').text();
const isEmpty = (w: VueWrapper) => w.find('.prompt-text').classes().includes('invisible') && !w.find('.agent-card').classes().includes('is-solid');
function isFinal(w: VueWrapper) {
  return !w.find('.prompt-text').classes().includes('invisible')
    && w.find('.agent-card').classes().includes('is-solid')
    && w.findAll('.chat-bubble:not(.invisible)').length === 2
    && w.find('[data-approved]').exists()
    && w.text().includes(copy.live)
    && activeTab(w).includes(copy.tabs.whatsapp);
}

async function start(props: Record<string, unknown> = {}) {
  const w = mount(AgentBuildHero, { props: { copy, ...props } });
  await nextTick();
  FakeIntersectionObserver.trigger(true);
  await nextTick();
  return w;
}

describe('AgentBuildHero', () => {
  let restore: () => void;

  beforeEach(async () => {
    vi.useFakeTimers();
    mount(defineComponent({ setup: () => () => h('div') })).unmount();
    await vi.runAllTimersAsync();
    restore = installIntersectionObserver();
  });

  afterEach(() => {
    restore();
    setReducedMotion(false);
    localStorage.clear();
    delete document.documentElement.dataset.motion;
    vi.useRealTimers();
  });

  it('hydrates without a mismatch', async () => {
    vi.useRealTimers();
    expect(await hydrationWarnings(AgentBuildHero, { copy })).toEqual([]);
  });

  it('renders the final frame on the server', async () => {
    const html = await renderToString(createSSRApp({ render: () => h(AgentBuildHero, { copy }) }));
    expect(html).toContain(copy.ask);
    expect(html).toContain(copy.answer);
    expect(html).toContain(copy.live);
    expect(html).toContain(copy.approved);
    expect(html).toMatch(/channel-tab[^"]*tab-active[^>]*>[\s\S]*?WhatsApp/);
    expect(html).not.toContain('is-typing');
    expect(html).not.toContain('invisible');
    expect(html).not.toContain('is-shown');
  });

  it('shows the empty frame only once the intro cue at 0 fires', async () => {
    const w = await start();
    expect(isFinal(w)).toBe(true);
    await vi.advanceTimersByTimeAsync(0);
    expect(isEmpty(w)).toBe(true);
    w.unmount();
  });

  it('lands the intro cues at the designer times', async () => {
    const w = await start();
    await vi.advanceTimersByTimeAsync(200);
    expect(w.find('.prompt-box').classes()).toContain('is-typing');
    await vi.advanceTimersByTimeAsync(2100);
    expect(w.find('.prompt-box .btn-shove').classes()).toContain('is-pressing');
    await vi.advanceTimersByTimeAsync(300);
    expect(w.find('.loading').exists()).toBe(true);
    await vi.advanceTimersByTimeAsync(800);
    expect(w.find('.loading').exists()).toBe(false);
    expect(w.find('.agent-card').classes()).toContain('is-shown');
    expect(w.find('.card-row').classes()).toContain('invisible');
    await vi.advanceTimersByTimeAsync(400);
    expect(w.findAll('.card-row.is-shown')).toHaveLength(5);
    await vi.advanceTimersByTimeAsync(800);
    expect(w.find('.agent-card .btn-shove').classes()).toContain('is-pressing');
    expect(w.text()).not.toContain(copy.live);
    await vi.advanceTimersByTimeAsync(400);
    expect(w.text()).toContain(copy.live);
    expect(activeTab(w)).toContain(copy.tabs.whatsapp);
    w.unmount();
  });

  it('cycles WhatsApp, Your app and Try it every 3000ms with the approval before the answer', async () => {
    const w = await start();
    await vi.advanceTimersByTimeAsync(5000);
    await vi.advanceTimersByTimeAsync(10);
    expect(activeTab(w)).toContain(copy.tabs.whatsapp);
    expect(w.findAll('.chat-bubble.invisible')).toHaveLength(2);
    await vi.advanceTimersByTimeAsync(100);
    expect(w.findAll('.chat-bubble.invisible')).toHaveLength(1);
    expect(w.find('[data-approved]').exists()).toBe(false);
    await vi.advanceTimersByTimeAsync(400);
    expect(w.find('[data-approved]').exists()).toBe(true);
    expect(w.findAll('.chat-bubble.invisible')).toHaveLength(1);
    await vi.advanceTimersByTimeAsync(400);
    expect(w.findAll('.chat-bubble.invisible')).toHaveLength(0);
    await vi.advanceTimersByTimeAsync(2000);
    expect(w.findAll('.chat-bubble.is-clearing')).toHaveLength(2);
    await vi.advanceTimersByTimeAsync(100);
    expect(activeTab(w)).toContain(copy.tabs.app);
    await vi.advanceTimersByTimeAsync(3000);
    expect(activeTab(w)).toContain(copy.tabs.try);
    await vi.advanceTimersByTimeAsync(3000);
    expect(activeTab(w)).toContain(copy.tabs.whatsapp);
    w.unmount();
  });

  it('replays the intro after leaving view mid-intro', async () => {
    const w = await start();
    await vi.advanceTimersByTimeAsync(1000);
    expect(w.find('.prompt-box').classes()).toContain('is-typing');
    FakeIntersectionObserver.trigger(false);
    await nextTick();
    expect(isFinal(w)).toBe(true);
    FakeIntersectionObserver.trigger(true);
    await nextTick();
    await vi.advanceTimersByTimeAsync(0);
    expect(isEmpty(w)).toBe(true);
    w.unmount();
  });

  it('starts no timer under reduced motion at mount', async () => {
    setReducedMotion(true);
    const w = await start();
    expect(vi.getTimerCount()).toBe(0);
    expect(isFinal(w)).toBe(true);
    w.unmount();
  });

  it('shows the final frame and stops when reduced motion turns on mid-loop', async () => {
    const w = await start();
    await vi.advanceTimersByTimeAsync(9200);
    expect(activeTab(w)).toContain(copy.tabs.app);
    setReducedMotion(true);
    await nextTick();
    expect(isFinal(w)).toBe(true);
    expect(vi.getTimerCount()).toBe(0);
    w.unmount();
  });

  it('pins a frame and starts no timer', async () => {
    const w = await start({ frame: 'typed' });
    expect(vi.getTimerCount()).toBe(0);
    expect(w.find('.prompt-text').classes()).not.toContain('invisible');
    expect(w.find('.agent-card').classes()).not.toContain('is-solid');
    w.unmount();
  });

  it('switches the pane from the keyboard and stops the timers', async () => {
    const w = mount(AgentBuildHero, { props: { copy }, attachTo: document.body });
    await nextTick();
    FakeIntersectionObserver.trigger(true);
    await nextTick();
    await vi.advanceTimersByTimeAsync(6000);
    const tabs = w.findAll('[role="tab"]');
    (tabs[0]!.element as HTMLElement).focus();
    await tabs[0]!.trigger('keydown', { key: 'ArrowRight' });
    await nextTick();
    expect(tabs[1]!.attributes('aria-selected')).toBe('true');
    expect(document.activeElement).toBe(tabs[1]!.element);
    expect(w.find('[role="tabpanel"] [role="img"]').attributes('aria-label')).toContain(copy.tabs.app);
    expect(vi.getTimerCount()).toBe(0);
    expect(localStorage.getItem('altalune-motion')).toBeNull();
    w.unmount();
  });

  it('holds the picked pane mid-loop with the pretty JSON and no timer', async () => {
    const w = await start();
    await vi.advanceTimersByTimeAsync(1000);
    await w.setProps({ picked: 'app' });
    await nextTick();
    expect(vi.getTimerCount()).toBe(0);
    expect(activeTab(w)).toContain(copy.tabs.app);
    expect(w.findAll('pre').map(p => p.element.textContent)).toEqual([apiJson('message', copy.ask), apiJson('reply', copy.answer)]);
    expect(localStorage.getItem('altalune-motion')).toBeNull();
    w.unmount();
  });

  it('clears the pick when Play follows Pause, and the loop runs again', async () => {
    const w = mount(AgentBuildHero, { props: { 'copy': copy, 'picked': 'try' as const, 'onUpdate:picked': (v: unknown) => w.setProps({ picked: v as null }) } });
    await nextTick();
    FakeIntersectionObserver.trigger(true);
    await nextTick();
    expect(vi.getTimerCount()).toBe(0);
    setReducedMotion(true);
    await nextTick();
    setReducedMotion(false);
    await nextTick();
    await nextTick();
    expect(w.emitted('update:picked')).toEqual([[null]]);
    expect(vi.getTimerCount()).toBeGreaterThan(0);
    w.unmount();
  });

  it('switches the pane under reduced motion at mount, with no timer', async () => {
    setReducedMotion(true);
    localStorage.clear();
    const w = await start();
    await w.findAll('[role="tab"]')[2]!.trigger('click');
    expect(activeTab(w)).toContain(copy.tabs.try);
    expect(vi.getTimerCount()).toBe(0);
    w.unmount();
  });

  it('holds the shown tab while focus is in the tablist', async () => {
    const w = mount(AgentBuildHero, { props: { copy }, attachTo: document.body });
    await nextTick();
    FakeIntersectionObserver.trigger(true);
    await nextTick();
    await vi.advanceTimersByTimeAsync(5000 + 3100);
    const shown = w.find('[role="tab"][aria-selected="true"]');
    expect(shown.text()).toBe(copy.tabs.app);
    await shown.trigger('focusin');
    await vi.advanceTimersByTimeAsync(9000);
    expect(w.find('[role="tab"][aria-selected="true"]').text()).toBe(copy.tabs.app);
    expect(w.find('[role="tab"][tabindex="0"]').text()).toBe(copy.tabs.app);
    expect(vi.getTimerCount()).toBe(0);
    expect(localStorage.getItem('altalune-motion')).toBeNull();
    w.unmount();
  });

  it('never labels a tab ChatGPT or Claude', async () => {
    const w = await start();
    for (const tab of w.findAll('.channel-tab')) {
      expect(tab.text()).not.toMatch(/ChatGPT|Claude/);
    }
    expect(w.findAll('.channel-tab').map(t => t.text())).toEqual([copy.tabs.whatsapp, copy.tabs.app, copy.tabs.try]);
    w.unmount();
  });
});
