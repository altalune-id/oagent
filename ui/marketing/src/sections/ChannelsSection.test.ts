import { mount } from '@vue/test-utils';
import { describe, expect, it } from 'vite-plus/test';
import { id } from '../content/id';
import { apiJson } from '../mocks/apiJson';
import ChannelsSection from './ChannelsSection.vue';

describe('ChannelsSection', () => {
  const wrapper = mount(ChannelsSection, { props: { copy: id.channels, mocks: id.mocks.channels, hero: id.mocks.hero } });

  it('draws one labeled picture with a real chat and a real API call', () => {
    const picture = wrapper.find('[role="img"]');
    expect(picture.attributes('aria-label')).toBe(id.mocks.channels.alt);
    for (const text of [id.mocks.hero.ask, id.mocks.hero.answer, id.mocks.hero.apiPath.replace(/^\w+ /, ''), id.mocks.channels.voiceNote, id.mocks.channels.photo]) {
      expect(picture.text()).toContain(text);
    }
    expect(picture.find('button, a, [tabindex]').exists()).toBe(false);
    expect(picture.find('wbr').exists()).toBe(false);
    expect(picture.findComponent({ name: 'MockUrlBar' }).exists()).toBe(true);
    expect(picture.find('.break-all').exists()).toBe(false);
    expect(picture.text()).not.toMatch(/\b[A-Z]+(?:_[A-Z]+)+\b/);
    const pres = picture.findAll('pre');
    expect(pres.map(p => p.element.textContent)).toEqual([apiJson('message', id.mocks.hero.ask), apiJson('reply', id.mocks.hero.answer)]);
    for (const pre of pres) {
      expect(pre.classes()).toEqual(expect.arrayContaining(['whitespace-pre-wrap', '[overflow-wrap:anywhere]']));
    }
  });

  it('links to the ban-risk answer, opens it, scrolls to it and focuses its question', async () => {
    const faq = document.createElement('details');
    faq.id = 'faq-5';
    const summary = document.createElement('summary');
    faq.append(summary);
    document.body.append(faq);
    const w = mount(ChannelsSection, { props: { copy: id.channels, mocks: id.mocks.channels, hero: id.mocks.hero }, attachTo: document.body });
    const link = w.find('a[href="#faq-5"]');
    expect(link.text()).toContain(id.channels.risk);
    const event = new MouseEvent('click', { bubbles: true, cancelable: true });
    link.element.dispatchEvent(event);
    expect(faq.open).toBe(true);
    expect(event.defaultPrevented).toBe(true);
    expect(location.hash).toBe('#faq-5');
    expect(document.activeElement).toBe(summary);
    faq.open = false;
    link.element.dispatchEvent(new MouseEvent('click', { bubbles: true, cancelable: true }));
    expect(faq.open).toBe(true);
    w.unmount();
    faq.remove();
  });
});
