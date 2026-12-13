import type { VueWrapper } from '@vue/test-utils';
import { mount } from '@vue/test-utils';
import { afterEach, beforeEach, describe, expect, it, vi } from 'vite-plus/test';
import { createSSRApp, h, nextTick } from 'vue';
import { renderToString } from 'vue/server-renderer';
import { setReducedMotion } from '../shared/composables/useReducedMotion';
import { FakeIntersectionObserver } from '../shared/testing/fakes';
import { hydrationWarnings } from '../shared/testing/hydrate';
import { setUpTimers } from './loopTest';
import { spendCopyEn as copy } from './samples';
import SpendCapMeter from './SpendCapMeter.vue';

const fill = (w: VueWrapper) => w.find('.spend-fill');
const badge = (w: VueWrapper) => w.find('[data-limit]');
const isFinal = (w: VueWrapper) => fill(w).attributes('style')!.includes('width: var(--to)') && badge(w).exists();

async function start(props: Record<string, unknown> = {}) {
  const w = mount(SpendCapMeter, { props: { copy, ...props } });
  await nextTick();
  FakeIntersectionObserver.trigger(true);
  await nextTick();
  return w;
}

describe('SpendCapMeter', () => {
  let teardown: () => void;

  beforeEach(async () => {
    teardown = await setUpTimers();
  });

  afterEach(() => teardown());

  it('hydrates without a mismatch', async () => {
    vi.useRealTimers();
    expect(await hydrationWarnings(SpendCapMeter, { copy })).toEqual([]);
  });

  it('shows the full bar and the limit badge on the server', async () => {
    const html = await renderToString(createSSRApp({ render: () => h(SpendCapMeter, { copy }) }));
    expect(html).toMatch(/--to: ?100%/);
    expect(html).toContain(copy.limitReached);
    expect(html).toContain(copy.label);
    expect(html).not.toContain('is-running');
  });

  it('runs the loop cues at 0, 1700 and 5600', async () => {
    const w = await start();
    expect(isFinal(w)).toBe(true);
    await vi.advanceTimersByTimeAsync(0);
    expect(fill(w).classes()).toContain('is-running');
    expect(badge(w).exists()).toBe(false);
    await vi.advanceTimersByTimeAsync(1700);
    expect(badge(w).exists()).toBe(true);
    await vi.advanceTimersByTimeAsync(3900);
    expect(fill(w).classes()).not.toContain('is-running');
    expect(fill(w).attributes('style')).toContain('width: 0');
    expect(badge(w).exists()).toBe(false);
    w.unmount();
  });

  it('shows the final frame and stops when reduced motion turns on mid-loop', async () => {
    const w = await start();
    await vi.advanceTimersByTimeAsync(500);
    expect(isFinal(w)).toBe(false);
    setReducedMotion(true);
    await nextTick();
    expect(isFinal(w)).toBe(true);
    expect(vi.getTimerCount()).toBe(0);
    w.unmount();
  });

  it('shows the amount large in mono over a thick bar, with the cap muted', () => {
    const w = mount(SpendCapMeter, { props: { copy } });
    expect(w.classes()).toEqual(expect.arrayContaining(['brutal', 'shadow-pop', 'min-h-[290px]', 'bg-base-100']));
    const amount = w.find('[data-amount]');
    expect(amount.classes()).toEqual(expect.arrayContaining(['font-mono', 'font-bold']));
    expect(amount.text().replace(/\s+/g, ' ')).toBe(copy.amount);
    expect(amount.find('span').text()).toBe(`/ ${copy.amount.split(' / ')[1]}`);
    expect(fill(w).element.parentElement!.classList).toContain('h-[26px]');
  });

  it('fills to toPercent', () => {
    expect(mount(SpendCapMeter, { props: { copy, toPercent: 50 } }).find('.spend-fill').attributes('style')).toContain('--to: 50%');
  });
});
