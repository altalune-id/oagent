import type { VueWrapper } from '@vue/test-utils';
import { mount } from '@vue/test-utils';
import { afterEach, beforeEach, describe, expect, it, vi } from 'vite-plus/test';
import { createSSRApp, h, nextTick } from 'vue';
import { renderToString } from 'vue/server-renderer';
import { setReducedMotion } from '../shared/composables/useReducedMotion';
import { FakeIntersectionObserver } from '../shared/testing/fakes';
import { hydrationWarnings } from '../shared/testing/hydrate';
import ApprovalMock from './ApprovalMock.vue';
import { setUpTimers } from './loopTest';
import { approvalCopyEn as copy } from './samples';

const reply = (w: VueWrapper) => w.find('[data-reply]');
const stamp = (w: VueWrapper) => w.find('.approve-stamp');
const ask = (w: VueWrapper) => w.find('[data-ask]');
const isFinal = (w: VueWrapper) => !reply(w).classes().includes('invisible') && stamp(w).exists() && !ask(w).exists();

async function start(props: Record<string, unknown> = {}) {
  const w = mount(ApprovalMock, { props: { copy, ...props } });
  await nextTick();
  FakeIntersectionObserver.trigger(true);
  await nextTick();
  return w;
}

describe('ApprovalMock', () => {
  let teardown: () => void;

  beforeEach(async () => {
    teardown = await setUpTimers();
  });

  afterEach(() => teardown());

  it('hydrates without a mismatch', async () => {
    vi.useRealTimers();
    expect(await hydrationWarnings(ApprovalMock, { copy })).toEqual([]);
  });

  it('shows the reply and the stamp on the server', async () => {
    const html = await renderToString(createSSRApp({ render: () => h(ApprovalMock, { copy }) }));
    for (const text of [copy.preview, copy.tool, copy.replyPrompt, copy.reply, copy.approved]) {
      expect(html).toContain(text);
    }
    expect(html).not.toContain(copy.askEvery);
    expect(html).not.toContain('invisible');
    expect(html).not.toContain('is-shown');
  });

  it('draws a light chat card with the request, the tool row and the reply', () => {
    const w = mount(ApprovalMock, { props: { copy } });
    expect(w.classes()).toEqual(expect.arrayContaining(['brutal', 'shadow-pop', 'min-h-[290px]', 'bg-[var(--chat-bg)]']));
    expect(w.find('[data-tool]').text()).toBe(copy.tool);
    expect(w.find('[data-tool]').element.parentElement!.contains(stamp(w).element)).toBe(true);
    expect(w.find('.bg-neutral').exists()).toBe(false);
  });

  it('runs the loop cues at 0, 2000, 2300 and 5600', async () => {
    const w = await start();
    expect(isFinal(w)).toBe(true);
    await vi.advanceTimersByTimeAsync(0);
    expect(reply(w).classes()).toContain('invisible');
    expect(stamp(w).exists()).toBe(false);
    expect(ask(w).text()).toBe(copy.askEvery);
    await vi.advanceTimersByTimeAsync(2000);
    expect(reply(w).classes()).toContain('is-shown');
    expect(stamp(w).exists()).toBe(false);
    await vi.advanceTimersByTimeAsync(300);
    expect(stamp(w).classes()).toContain('is-shown');
    expect(ask(w).exists()).toBe(false);
    await vi.advanceTimersByTimeAsync(3300);
    expect(reply(w).classes()).toContain('is-clearing');
    await vi.advanceTimersByTimeAsync(400);
    expect(reply(w).classes()).toContain('invisible');
    w.unmount();
  });

  it('shows the final frame and stops when reduced motion turns on mid-loop', async () => {
    const w = await start();
    await vi.advanceTimersByTimeAsync(1000);
    expect(isFinal(w)).toBe(false);
    setReducedMotion(true);
    await nextTick();
    expect(isFinal(w)).toBe(true);
    expect(vi.getTimerCount()).toBe(0);
    w.unmount();
  });

  it('pins the pending frame without a timer', async () => {
    const w = await start({ frame: 'pending' });
    expect(vi.getTimerCount()).toBe(0);
    expect(reply(w).classes()).toContain('invisible');
    w.unmount();
  });
});
