import { mount } from '@vue/test-utils';
import { describe, expect, it } from 'vite-plus/test';
import { en } from '../content/en';
import PlugInSection from './PlugInSection.vue';

describe('PlugInSection', () => {
  const wrapper = mount(PlugInSection, { props: { copy: en.plugIn, copyBar: en.copyBar, mocks: en.mocks.steps, pauseLabel: 'Pause', playLabel: 'Play' } });

  it('leads with the line and the name rotator', () => {
    expect(wrapper.find('h2').text()).toBe(en.plugIn.title);
    expect(wrapper.text()).toContain(en.plugIn.line);
    expect(wrapper.text()).toContain(en.plugIn.ask);
  });

  it('puts the switch and one visible copy button inside step 1', () => {
    expect(wrapper.find('details').exists()).toBe(false);
    expect(wrapper.find('code').exists()).toBe(false);
    expect(wrapper.findAll('button[title]')).toHaveLength(1);
    const steps = wrapper.findAll('[data-step]');
    expect(steps[0]!.find('[role="tablist"]').exists()).toBe(true);
    expect(steps[0]!.find('button[title]').exists()).toBe(true);
    expect(wrapper.find('[data-typed]').exists()).toBe(false);
  });

  it('draws steps 2 and 3 as hidden pictures', () => {
    const steps = wrapper.findAll('[data-step]');
    const signIn = steps[1]!.find('[data-mock="sign-in"]');
    expect(signIn.attributes('aria-hidden')).toBe('true');
    expect(signIn.text()).toContain(en.mocks.steps.signIn);
    const chat = steps[2]!.find('[data-mock="chat"]');
    expect(chat.attributes('aria-hidden')).toBe('true');
    expect(chat.find('.chat-bubble').text()).toBe(en.mocks.steps.ask);
    expect(wrapper.find('[data-mock] a, [data-mock] button').exists()).toBe(false);
  });

  it('pins step 1 when the switch asks', async () => {
    await wrapper.findAll('[role="tab"]')[1]!.trigger('click');
    expect(wrapper.findAll('[data-step]')[0]!.classes()).toContain('border-primary');
  });
});
