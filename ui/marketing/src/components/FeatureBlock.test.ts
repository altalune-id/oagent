import { mount } from '@vue/test-utils';
import { describe, expect, it } from 'vite-plus/test';
import FeatureBlock from './FeatureBlock.vue';

const props = {
  title: 'Title',
  body: 'Body',
  image: { src: '/shot.png', alt: 'A shot', width: 1200, height: 800 },
};

describe('FeatureBlock', () => {
  it('renders the image with alt, width and height', () => {
    const img = mount(FeatureBlock, { props }).find('img');
    expect(img.attributes()).toMatchObject({
      src: '/shot.png',
      alt: 'A shot',
      width: '1200',
      height: '800',
    });
  });

  it('replaces the image with the visual slot', () => {
    const wrapper = mount(FeatureBlock, { props, slots: { visual: '<b class="v">V</b>' } });
    expect(wrapper.find('.v').exists()).toBe(true);
    expect(wrapper.find('img').exists()).toBe(false);
  });

  it('swaps the order class with reverse', () => {
    const plain = mount(FeatureBlock, { props }).find('[data-visual]').classes();
    const reversed = mount(FeatureBlock, { props: { ...props, reverse: true } })
      .find('[data-visual]')
      .classes();
    expect(plain).not.toContain('lg:order-first');
    expect(reversed).toContain('lg:order-first');
  });
});
