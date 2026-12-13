import { mount } from '@vue/test-utils';
import { vi } from 'vite-plus/test';
import { defineComponent, h } from 'vue';
import { setReducedMotion } from '../shared/composables/useReducedMotion';
import { installIntersectionObserver } from '../shared/testing/fakes';

export async function setUpTimers(): Promise<() => void> {
  vi.useFakeTimers();
  mount(defineComponent({ setup: () => () => h('div') })).unmount();
  await vi.runAllTimersAsync();
  const restore = installIntersectionObserver();
  return () => {
    restore();
    setReducedMotion(false);
    localStorage.clear();
    delete document.documentElement.dataset.motion;
    vi.useRealTimers();
  };
}
