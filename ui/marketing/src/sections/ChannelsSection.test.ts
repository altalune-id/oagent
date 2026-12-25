import { mount } from '@vue/test-utils';
import { describe, expect, it } from 'vite-plus/test';
import { id } from '../content/id';
import { appHost } from '../site';
import ChannelsSection from './ChannelsSection.vue';

describe('ChannelsSection', () => {
  const wrapper = mount(ChannelsSection, { props: { copy: id.channels, mocks: id.mocks.channels, hero: id.mocks.hero } });

  it('draws one labeled picture of WhatsApp, the website chat and the app', () => {
    const picture = wrapper.find('[role="img"]');
    const { channels, hero } = id.mocks;
    expect(picture.attributes('aria-label')).toBe(channels.alt);
    const cards = picture.findAll('.card');
    expect(cards.map(card => card.find('p').text())).toEqual([
      'WhatsApp',
      channels.site,
      expect.stringContaining(channels.app),
    ]);
    for (const card of cards) {
      expect(card.text()).toContain(hero.ask);
      expect(card.text()).toContain(hero.answer);
    }
    expect(cards[0]!.text()).toContain(channels.voiceNote);
    expect(cards[0]!.text()).toContain(channels.photo);
    expect(cards[1]!.findComponent({ name: 'MockUrlBar' }).text()).toContain(hero.agent.knowledge);
    expect(cards[2]!.find('.badge').text()).toBe(channels.sdk);
    expect(picture.find('button, a, input, textarea, [tabindex]').exists()).toBe(false);
    expect(picture.find('wbr').exists()).toBe(false);
    expect(picture.find('.break-all').exists()).toBe(false);
    expect(picture.text()).not.toMatch(/\b[A-Z]+(?:_[A-Z]+)+\b/);
    const pres = picture.findAll('pre');
    expect(pres.map(p => p.element.textContent)).toEqual([
      `baseURL: "https://${appHost}/api/v1/openai"\napiKey: "${channels.key}"\nmodel: "${channels.agentId}"`,
      hero.ask,
      hero.answer,
    ]);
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
