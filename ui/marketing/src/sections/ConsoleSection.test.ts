import { mount } from '@vue/test-utils';
import { afterEach, beforeEach, describe, expect, it } from 'vite-plus/test';
import { nextTick } from 'vue';
import { en } from '../content/en';
import { removeIntersectionObserver } from '../shared/testing/fakes';
import ConsoleSection from './ConsoleSection.vue';

describe('ConsoleSection', () => {
  let restore: () => void;

  beforeEach(() => {
    restore = removeIntersectionObserver();
  });

  afterEach(() => restore());

  it('shows all four cards when IntersectionObserver is missing', async () => {
    const wrapper = mount(ConsoleSection, { props: { copy: en.console, mocks: en.mocks.console } });
    await nextTick();
    await nextTick();
    expect(wrapper.findAll('.reveal')).toHaveLength(4);
    expect(wrapper.find('.grid').classes()).toEqual(expect.arrayContaining(['md:grid-cols-2', 'lg:grid-cols-3']));
    expect(wrapper.findAll('.lg\\:col-span-2')).toHaveLength(2);
    expect(wrapper.find('[data-inview="false"]').exists()).toBe(false);
  });
});
