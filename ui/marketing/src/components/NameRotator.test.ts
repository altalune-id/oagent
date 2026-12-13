import { mount } from '@vue/test-utils';
import { afterEach, beforeEach, describe, expect, it, vi } from 'vite-plus/test';
import { createSSRApp, defineComponent, h, nextTick } from 'vue';
import { renderToString } from 'vue/server-renderer';
import { setReducedMotion } from '../shared/composables/useReducedMotion';
import { FakeIntersectionObserver, installIntersectionObserver } from '../shared/testing/fakes';
import NameRotator from './NameRotator.vue';

const names = ['ChatGPT', 'Claude', 'Cursor', 'your AI'];
const shown = (w: ReturnType<typeof mount>) => w.find('[data-name]').text();

describe('NameRotator', () => {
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

  it('renders the resting name on the server and lists every name for screen readers', async () => {
    const html = await renderToString(createSSRApp({ render: () => h(NameRotator, { names }) }));
    expect(html).toContain('your AI');
    expect(html).toContain('ChatGPT, Claude, Cursor, your AI');
  });

  it('steps through each name every 2800ms, then rests on the last', async () => {
    const w = mount(NameRotator, { props: { names } });
    await nextTick();
    FakeIntersectionObserver.trigger(true);
    await nextTick();
    expect(shown(w)).toBe('your AI');
    await vi.advanceTimersByTimeAsync(0);
    expect(shown(w)).toBe('ChatGPT');
    await vi.advanceTimersByTimeAsync(2800);
    expect(shown(w)).toBe('Claude');
    await vi.advanceTimersByTimeAsync(2800);
    expect(shown(w)).toBe('Cursor');
    await vi.advanceTimersByTimeAsync(2800);
    expect(shown(w)).toBe('your AI');
    expect(vi.getTimerCount()).toBe(0);
    w.unmount();
  });

  it('shows only the resting name under reduced motion', async () => {
    setReducedMotion(true);
    const w = mount(NameRotator, { props: { names } });
    await nextTick();
    FakeIntersectionObserver.trigger(true);
    await nextTick();
    await vi.advanceTimersByTimeAsync(3000);
    expect(shown(w)).toBe('your AI');
    expect(vi.getTimerCount()).toBe(0);
    w.unmount();
  });
});
