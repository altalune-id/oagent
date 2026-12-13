import { mount } from '@vue/test-utils';
import { afterEach, beforeEach, describe, expect, it } from 'vite-plus/test';
import { createSSRApp, h, nextTick } from 'vue';
import { renderToString } from 'vue/server-renderer';
import { FakeIntersectionObserver, installIntersectionObserver } from '../shared/testing/fakes';
import StickyCta from './StickyCta.vue';

const props = { label: 'Build your first agent', href: 'https://example.test/login', after: 'top' };

describe('StickyCta', () => {
  let restore: () => void;
  let hero: HTMLElement;

  function place(bottom: number) {
    hero.getBoundingClientRect = () => ({ bottom, top: bottom - 600 }) as DOMRect;
  }

  beforeEach(() => {
    restore = installIntersectionObserver();
    hero = document.createElement('section');
    hero.id = 'top';
    document.body.append(hero);
    place(600);
  });

  afterEach(() => {
    hero.remove();
    restore();
  });

  it('renders nothing on the server', async () => {
    const html = await renderToString(createSSRApp({ render: () => h(StickyCta, props) }));
    expect(html).not.toContain('<a');
    expect(html).not.toContain(props.label);
  });

  it('stays hidden at the top of the page', async () => {
    const w = mount(StickyCta, { props, attachTo: document.body });
    await nextTick();
    expect(w.find('a').exists()).toBe(false);
    w.unmount();
  });

  it('shows the CTA once the hero has scrolled away, and hides it when the hero returns', async () => {
    const w = mount(StickyCta, { props, attachTo: document.body });
    await nextTick();
    FakeIntersectionObserver.trigger(true);
    await nextTick();
    expect(w.find('a').exists()).toBe(false);
    place(-10);
    FakeIntersectionObserver.trigger(false);
    await nextTick();
    const link = w.find('a');
    expect(link.attributes('href')).toBe(props.href);
    expect(link.text()).toBe(props.label);
    expect(w.find('.sticky-cta').classes()).toEqual(expect.arrayContaining(['sm:hidden', 'fixed', 'bottom-0']));
    place(200);
    FakeIntersectionObserver.trigger(true);
    await nextTick();
    expect(w.find('a').exists()).toBe(false);
    w.unmount();
  });

  it('shows on a load already scrolled past the hero', async () => {
    place(-50);
    const w = mount(StickyCta, { props, attachTo: document.body });
    await nextTick();
    await nextTick();
    expect(w.find('a').exists()).toBe(true);
    w.unmount();
  });
});
