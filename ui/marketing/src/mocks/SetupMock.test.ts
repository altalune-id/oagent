import type { VueWrapper } from '@vue/test-utils';
import { mount } from '@vue/test-utils';
import { afterEach, beforeEach, describe, expect, it, vi } from 'vite-plus/test';
import { createSSRApp, h, nextTick } from 'vue';
import { renderToString } from 'vue/server-renderer';
import { en } from '../content/en';
import { setReducedMotion } from '../shared/composables/useReducedMotion';
import { FakeIntersectionObserver } from '../shared/testing/fakes';
import { hydrationWarnings } from '../shared/testing/hydrate';
import { setUpTimers } from './loopTest';
import SetupMock from './SetupMock.vue';

const copy = en.setup;
const persona = (w: VueWrapper) => w.find('[data-persona]').text();
const reply = (w: VueWrapper) => w.find('[data-reply]');
const secondAsk = (w: VueWrapper) => w.findAll('[data-ask]')[1]!;
const chip = (w: VueWrapper) => w.find('[data-version]').text();
const shown = (el: ReturnType<VueWrapper['find']>) => !el.classes().includes('invisible');
const isFinal = (w: VueWrapper) => persona(w) === copy.personaAfter && shown(secondAsk(w)) && shown(reply(w)) && chip(w) === copy.versions[2];

async function start() {
  const w = mount(SetupMock, { props: { copy } });
  await nextTick();
  FakeIntersectionObserver.trigger(true);
  await nextTick();
  return w;
}

describe('SetupMock', () => {
  let teardown: () => void;

  beforeEach(async () => {
    teardown = await setUpTimers();
  });

  afterEach(() => teardown());

  it('hydrates without a mismatch', async () => {
    vi.useRealTimers();
    expect(await hydrationWarnings(SetupMock, { copy })).toEqual([]);
  });

  it('renders the end state on the server: both asks, the v1 reply and the v2 reply', async () => {
    const html = (await renderToString(createSSRApp({ render: () => h(SetupMock, { copy }) }))).replace(/&quot;/g, '"').replace(/&#39;/g, '\'');
    for (const text of [copy.personaAfter, copy.replyBefore, copy.replyAfter, copy.labels.v1, copy.versions[2], copy.labels.identity, copy.labels.persona, copy.labels.instructions, copy.publish]) {
      expect(html).toContain(text);
    }
    expect(html.split(copy.customer)).toHaveLength(3);
    expect(html.match(/data-persona[^>]*>([^<]*)</)![1]!.trim()).toBe(copy.personaAfter);
    expect(html).not.toMatch(/class="[^"]*(?:chat-bubble|chat-header)[^"]*invisible/);
    for (const text of [en.knowledge.eyebrow, 'tokosaya.id', en.mocks.hero.agent.needsApproval, en.mocks.hero.agent.maxCost, 'toko__refund_order', '$0.50']) {
      expect(html).not.toContain(text);
    }
  });

  it('keeps the v1 reply and adds the v2 reply under it', () => {
    const w = mount(SetupMock, { props: { copy } });
    const v1 = w.find('[data-reply-v1]');
    expect(v1.text()).toContain(copy.labels.v1);
    expect(v1.text()).toContain(copy.replyBefore);
    expect(reply(w).text()).toBe(copy.replyAfter);
    expect(reply(w).classes()).toContain('chat-bubble-primary');
    expect(w.find('[data-reply-v2]').text()).toContain(copy.labels.v2);
    expect(v1.element.compareDocumentPosition(reply(w).element) & Node.DOCUMENT_POSITION_FOLLOWING).toBeTruthy();
  });

  it('sizes the persona box to the longer persona text, with no fixed minimum', () => {
    const w = mount(SetupMock, { props: { copy } });
    const box = w.find('[data-persona]').element.parentElement!;
    expect([...box.classList].some(c => c.startsWith('min-h-'))).toBe(false);
    const sizers = [...box.querySelectorAll('.invisible')].map(el => el.textContent?.trim());
    expect(sizers).toEqual([copy.personaBefore, copy.personaAfter]);
  });

  it('plays the cues: persona, second ask, v2 reply, then Publish v2', async () => {
    const w = await start();
    expect(isFinal(w)).toBe(true);
    await vi.advanceTimersByTimeAsync(0);
    expect(persona(w)).toBe(copy.personaBefore);
    expect(shown(secondAsk(w))).toBe(false);
    expect(shown(reply(w))).toBe(false);
    expect(chip(w)).toBe(copy.versions[0]);
    await vi.advanceTimersByTimeAsync(800);
    expect(persona(w)).toBe(copy.personaAfter);
    expect(chip(w)).toBe(copy.versions[1]);
    expect(shown(secondAsk(w))).toBe(false);
    await vi.advanceTimersByTimeAsync(1600);
    expect(shown(secondAsk(w))).toBe(true);
    expect(shown(reply(w))).toBe(false);
    await vi.advanceTimersByTimeAsync(600);
    expect(shown(reply(w))).toBe(true);
    await vi.advanceTimersByTimeAsync(1600);
    expect(w.find('[data-publish]').classes()).toContain('is-pressing');
    await vi.advanceTimersByTimeAsync(300);
    expect(w.find('[data-publish]').classes()).not.toContain('is-pressing');
    expect(chip(w)).toBe(copy.versions[2]);
    w.unmount();
  });

  it('shows the end state and stops when reduced motion turns on', async () => {
    const w = await start();
    await vi.advanceTimersByTimeAsync(1000);
    setReducedMotion(true);
    await nextTick();
    expect(isFinal(w)).toBe(true);
    expect(vi.getTimerCount()).toBe(0);
    w.unmount();
  });

  it('is one labeled picture with nothing interactive and no new stamp', () => {
    const w = mount(SetupMock, { props: { copy } });
    expect(w.attributes('role')).toBe('img');
    expect(w.attributes('aria-label')).toBe(copy.alt);
    expect(w.find('button, a, [tabindex], input, textarea').exists()).toBe(false);
    expect(w.find('.approve-stamp, [data-stamp]').exists()).toBe(false);
  });
});
