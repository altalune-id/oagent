import { mount } from '@vue/test-utils';
import { describe, expect, it } from 'vite-plus/test';
import { nextTick } from 'vue';
import { en } from '../content/en';
import ControlSection from './ControlSection.vue';
import HeroSection from './HeroSection.vue';
import PlugInSection from './PlugInSection.vue';
import SetupSection from './SetupSection.vue';

const labels = { pauseLabel: en.nav.pauseLabel, playLabel: en.nav.playLabel };

describe('looping stages', () => {
  it.each([
    ['hero', () => mount(HeroSection, { props: { copy: en.hero, mocks: en.mocks.hero, ...labels } })],
    ['plug-in story', () => mount(PlugInSection, { props: { copy: en.plugIn, copyBar: en.copyBar, mocks: en.mocks.steps, ...labels } })],
    ['setup stage', () => mount(SetupSection, { props: { copy: en.setup, knowledge: en.knowledge, knowledgeMock: en.mocks.knowledge, ...labels } })],
    ['approval loop', () => mount(ControlSection, { props: { copy: en.control, mocks: en.mocks, ...labels } })],
  ])('the %s has a pause button outside its picture', async (_, make) => {
    const w = make();
    await nextTick();
    const button = w.find(`button[aria-label="${en.nav.pauseLabel}"]`);
    expect(button.exists()).toBe(true);
    expect(button.element.closest('[role="img"]')).toBeNull();
    if (_ === 'plug-in story') {
      expect(button.classes()).toEqual(expect.arrayContaining(['top-3', 'right-3']));
      expect(button.classes()).not.toContain('-top-4');
    }
    if (_ === 'setup stage') {
      expect(button.classes()).toEqual(expect.arrayContaining(['-top-10', 'right-0', 'lg:-top-3']));
    }
    w.unmount();
  });
});
