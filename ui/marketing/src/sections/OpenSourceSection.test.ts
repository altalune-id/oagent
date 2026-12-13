import { mount } from '@vue/test-utils';
import { describe, expect, it } from 'vite-plus/test';
import { en } from '../content/en';
import OpenSourceSection from './OpenSourceSection.vue';

describe('OpenSourceSection', () => {
  const wrapper = mount(OpenSourceSection, { props: { copy: en.openSource, pricing: en.pricing } });

  it('lists the three ways to self-host, each with a docs link, and no command block', () => {
    expect(wrapper.find('.mockup-code').exists()).toBe(false);
    for (const option of en.openSource.selfHost.options) {
      expect(wrapper.find(`a[href="${option.href}"]`).text()).toContain(option.name);
    }
    expect(wrapper.text()).toContain(en.openSource.selfHost.stack);
    expect(wrapper.find('.break-all').exists()).toBe(false);
  });

  it('gives the cloud card its three points and no filler space', () => {
    const cloud = wrapper.find('[data-cloud]');
    expect(cloud.findAll('li').map(li => li.text())).toEqual(en.openSource.cloud.points);
    expect(cloud.find('.mt-auto').exists()).toBe(false);
    expect(cloud.find('.card-body').classes()).toContain('justify-between');
    expect(cloud.find('.card-body > p').classes()).toContain('grow-0');
  });

  it('puts the pricing row last, under both cards, on the grey band', () => {
    const section = wrapper.find('#open-source');
    expect(section.classes()).toEqual(expect.arrayContaining(['border-y-2', 'bg-base-200']));
    const pricing = section.find('#pricing');
    expect(pricing.exists()).toBe(true);
    expect(pricing.element.parentElement!.lastElementChild).toBe(pricing.element);
    for (const article of section.findAll('article')) {
      expect(article.element.compareDocumentPosition(pricing.element) & Node.DOCUMENT_POSITION_FOLLOWING).toBeTruthy();
    }
    expect(pricing.text()).toContain(en.pricing.body);
    expect(pricing.text()).toContain(en.pricing.note);
    expect(pricing.classes()).toEqual(expect.arrayContaining(['md:grid-cols-2', 'md:gap-x-7', 'border-2']));
    expect(pricing.classes().some(c => c.startsWith('px-'))).toBe(false);
    for (const p of pricing.findAll('p')) {
      expect(p.classes()).toContain('px-6');
    }
  });
});
