// @vitest-environment happy-dom
import { mount } from '@vue/test-utils';
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest';
import { defineComponent, h, nextTick, ref } from 'vue';
import { nearBottomPx, useStickToBottom } from './useStickToBottom';

let height = 2000;
let y = 0;

function scrollTo(top: number) {
  y = Math.max(0, Math.min(top, height - window.innerHeight));
  window.dispatchEvent(new Event('scroll'));
}

function harness() {
  const source = ref(0);
  let api!: ReturnType<typeof useStickToBottom>;
  const wrapper = mount(defineComponent({
    setup() {
      api = useStickToBottom(source);
      return () => h('div');
    },
  }));
  return { source, api: () => api, wrapper };
}

describe('useStickToBottom', () => {
  beforeEach(() => {
    height = 2000;
    y = 0;
    Object.defineProperty(document.documentElement, 'scrollHeight', { configurable: true, get: () => height });
    Object.defineProperty(window, 'scrollY', { configurable: true, get: () => y });
    Object.defineProperty(window, 'innerHeight', { configurable: true, value: 800 });
    vi.spyOn(window, 'scrollTo').mockImplementation(((o: ScrollToOptions) => scrollTo(o.top ?? 0)) as typeof window.scrollTo);
    vi.spyOn(window, 'scrollBy').mockImplementation(((o: ScrollToOptions) => scrollTo(y + (o.top ?? 0))) as typeof window.scrollBy);
  });

  afterEach(() => {
    vi.restoreAllMocks();
  });

  it('opens at the bottom and follows new content while the reader is near the bottom', async () => {
    const { source, wrapper } = harness();
    await nextTick();
    await nextTick();
    expect(y).toBe(1200);
    height = 2400;
    source.value++;
    await nextTick();
    await nextTick();
    expect(y).toBe(1600);
    wrapper.unmount();
  });

  it('stays put once the reader scrolls up, and jumps back on toBottom', async () => {
    const { source, api, wrapper } = harness();
    await nextTick();
    await nextTick();
    scrollTo(1200 - nearBottomPx - 1);
    expect(api().near.value).toBe(false);
    height = 2400;
    source.value++;
    await nextTick();
    await nextTick();
    expect(y).toBe(1200 - nearBottomPx - 1);
    api().toBottom();
    expect([y, api().near.value]).toEqual([1600, true]);
    wrapper.unmount();
  });

  it('keeps the view still while older content is prepended above it', async () => {
    const { api, wrapper } = harness();
    await nextTick();
    await nextTick();
    scrollTo(0);
    await api().keepPosition(async () => {
      height = 2600;
    });
    expect(y).toBe(600);
    wrapper.unmount();
    scrollTo(1800);
    expect(api().near.value).toBe(false);
  });
});
