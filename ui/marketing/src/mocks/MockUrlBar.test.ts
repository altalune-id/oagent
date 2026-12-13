import { mount } from '@vue/test-utils';
import { describe, expect, it } from 'vite-plus/test';
import MockUrlBar from './MockUrlBar.vue';

const props = { host: 'oagent.altalune.id', path: '/api/v1/agents/shop-support/runs', badge: 'API' };

describe('MockUrlBar', () => {
  const w = mount(MockUrlBar, { props });

  it('stays on one fixed-height line', () => {
    expect(w.classes()).toEqual(expect.arrayContaining(['h-8', 'flex-nowrap', 'whitespace-nowrap', 'overflow-hidden']));
    expect(w.find('wbr').exists()).toBe(false);
  });

  it('shows the host only below sm and the full URL truncated from sm', () => {
    const short = w.find('[data-url="host"]');
    const full = w.find('[data-url="full"]');
    expect(short.text()).toBe(props.host);
    expect(short.classes()).toEqual(expect.arrayContaining(['truncate', 'sm:hidden']));
    expect(full.text()).toBe(props.host + props.path);
    expect(full.classes()).toEqual(expect.arrayContaining(['hidden', 'truncate', 'sm:block']));
    expect(w.find('.badge').text()).toBe(props.badge);
  });

  it('draws no badge when none is given', () => {
    const bare = mount(MockUrlBar, { props: { host: props.host, path: '/agents/new' } });
    expect(bare.find('.badge').exists()).toBe(false);
  });
});
