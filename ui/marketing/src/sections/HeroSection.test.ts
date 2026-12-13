import { mount } from '@vue/test-utils';
import { afterAll, afterEach, beforeEach, describe, expect, it, vi } from 'vite-plus/test';
import { createSSRApp, h, nextTick } from 'vue';
import { renderToString } from 'vue/server-renderer';
import { AI_SETUP_OPEN } from '../components/aiSetup';
import { en } from '../content/en';
import { setUpTimers } from '../mocks/loopTest';
import { FakeIntersectionObserver } from '../shared/testing/fakes';
import { hydrationWarnings } from '../shared/testing/hydrate';
import { site } from '../site';
import HeroSection from './HeroSection.vue';

describe('HeroSection', () => {
  const wrapper = mount(HeroSection, { props: { copy: en.hero, mocks: en.mocks.hero, pauseLabel: 'Pause', playLabel: 'Play' } });

  afterAll(() => wrapper.unmount());

  it('keeps one phrase in the h1 and the rest outside it', () => {
    const h1 = wrapper.find('h1');
    expect(h1.text()).toContain(en.hero.prefix);
    expect(h1.find('.sr-only').text()).toBe(en.hero.phrases[0]);
    const outside = wrapper.findAll('.sr-only').filter(el => !h1.element.contains(el.element)).map(el => el.text()).join(' ');
    for (const phrase of en.hero.phrases.slice(1)) {
      expect(outside).toContain(phrase);
    }
  });

  it('links the primary CTA to login and the secondary CTA to the AI section', () => {
    const links = wrapper.findAll('a');
    const primary = links.find(a => a.text() === en.hero.primaryCta)!;
    expect(primary.attributes('href')).toBe(site.loginUrl);
    expect(primary.classes()).toEqual(['btn', 'btn-primary', 'btn-shove']);
    expect(links.find(a => a.text() === en.hero.secondaryCta)!.attributes('href')).toBe('#connect');
    expect(wrapper.find('code').exists()).toBe(false);
  });

  it('runs the stage over the bottom border of the band', () => {
    const section = wrapper.find('#top');
    expect(section.classes()).toContain('pb-0');
    expect(section.classes().some(c => /^(?:lg:)?pb-(?:16|24)$/.test(c))).toBe(false);
    const stage = wrapper.find('[role="group"]');
    const holder = stage.element.parentElement!;
    expect(holder.classList).toContain('-mb-0.5');
    expect(stage.classes()).toEqual(expect.arrayContaining(['rounded-t-box', 'border-b-0', 'overflow-hidden']));
    expect(stage.classes()).not.toContain('shadow-pop');
    expect(stage.classes().some(c => /^(?:\w+:)?(?:max-)?w-\[/.test(c))).toBe(false);
    const pause = wrapper.find('button[aria-label="Pause"]');
    expect(pause.element.parentElement).toBe(holder);
    expect(stage.element.contains(pause.element)).toBe(false);
    expect(pause.classes()).toEqual(expect.arrayContaining(['absolute', '-top-11', 'right-0', 'z-10']));
    expect(pause.classes()).not.toContain('-top-3');
  });

  it('draws a URL bar for a new agent at the top of the stage', () => {
    const stage = wrapper.find('[role="group"]');
    const bar = stage.findComponent({ name: 'MockUrlBar' });
    expect(bar.exists()).toBe(true);
    expect(bar.attributes('aria-hidden')).toBe('true');
    expect(bar.find('[data-url="full"]').text()).toContain('/agents/new');
    expect(stage.element.firstElementChild).toBe(bar.element);
  });

  it('keeps the tablist outside every picture', () => {
    const list = wrapper.find('[role="tablist"]');
    expect(list.exists()).toBe(true);
    expect(list.element.closest('[role="img"]')).toBeNull();
  });

  describe('pausing', () => {
    let teardown: () => void;

    beforeEach(async () => {
      teardown = await setUpTimers();
    });

    afterEach(() => teardown());

    async function running() {
      const w = mount(HeroSection, { props: { copy: en.hero, mocks: en.mocks.hero, pauseLabel: 'Pause', playLabel: 'Play' }, attachTo: document.body, global: { stubs: { PhraseRotator: true } } });
      await nextTick();
      FakeIntersectionObserver.trigger(true);
      await nextTick();
      await vi.advanceTimersByTimeAsync(6000);
      expect(vi.getTimerCount()).toBeGreaterThan(0);
      return w;
    }

    it('a tab click shows that pane and stops the hero timers', async () => {
      const w = await running();
      await w.findAll('[role="tab"]')[1]!.trigger('click');
      await nextTick();
      expect(w.find('[role="tab"][aria-selected="true"]').text()).toBe(en.mocks.hero.tabs.app);
      expect(vi.getTimerCount()).toBe(0);
      expect(localStorage.getItem('altalune-motion')).toBeNull();
      w.unmount();
    });

    it('the secondary CTA stops the hero timers, keeps WhatsApp and opens AI setup', async () => {
      const w = await running();
      const heard = vi.fn();
      window.addEventListener(AI_SETUP_OPEN, heard);
      const target = document.createElement('section');
      target.id = 'connect';
      document.body.append(target);
      const event = new MouseEvent('click', { bubbles: true, cancelable: true });
      w.findAll('a').find(a => a.text() === en.hero.secondaryCta)!.element.dispatchEvent(event);
      await nextTick();
      window.removeEventListener(AI_SETUP_OPEN, heard);
      target.remove();
      expect(event.defaultPrevented).toBe(true);
      expect(location.hash).toBe('#connect');
      expect(heard).toHaveBeenCalledTimes(1);
      expect(w.find('[role="tab"][aria-selected="true"]').text()).toBe(en.mocks.hero.tabs.whatsapp);
      expect(vi.getTimerCount()).toBe(0);
      expect(localStorage.getItem('altalune-motion')).toBeNull();
      w.unmount();
    });
  });

  it('renders WhatsApp selected on the server and hydrates cleanly', async () => {
    const props = { copy: en.hero, mocks: en.mocks.hero, pauseLabel: 'Pause', playLabel: 'Play' };
    const html = await renderToString(createSSRApp({ render: () => h(HeroSection, props) }));
    expect(html).toMatch(/<button[^>]*aria-selected="true"[^>]*>(?:(?!<\/button>)[\s\S])*WhatsApp/);
    expect(await hydrationWarnings(HeroSection, props)).toEqual([]);
  });
});
