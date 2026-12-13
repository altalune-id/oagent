import { mount } from '@vue/test-utils';
import { describe, expect, it } from 'vite-plus/test';
import PromptBox from './PromptBox.vue';
import { heroCopyEn, heroCopyId } from './samples';

const props = (text: string, typing = false) => ({ text, typing, typed: !typing, pressing: false, sendLabel: 'Send' });

describe('PromptBox', () => {
  it.each([heroCopyEn.prompt, heroCopyId.prompt])('sets --n to the length of "%s"', (text) => {
    const w = mount(PromptBox, { props: props(text) });
    expect(w.attributes('style')).toContain(`--n: ${text.length}`);
    expect(w.text()).toContain(text);
  });

  it('keeps the prompt on one truncated line beside Send', () => {
    const w = mount(PromptBox, { props: props(heroCopyId.prompt) });
    expect(w.classes()).toEqual(expect.arrayContaining(['min-h-14', 'items-center']));
    expect(w.find('.prompt-text').classes()).toEqual(expect.arrayContaining(['min-w-0', 'sm:truncate', 'break-words', 'text-xs', 'lg:text-sm']));
    expect(w.find('.prompt-text').classes()).not.toContain('truncate');
  });

  it('types only while typing is on', () => {
    expect(mount(PromptBox, { props: props(heroCopyEn.prompt, true) }).classes()).toContain('is-typing');
    expect(mount(PromptBox, { props: props(heroCopyEn.prompt) }).classes()).not.toContain('is-typing');
  });

  it('shows an empty box before typing starts', () => {
    const w = mount(PromptBox, { props: { ...props(heroCopyEn.prompt), typed: false } });
    expect(w.find('.prompt-text').classes()).toContain('invisible');
  });

  it('presses the send control without a button', () => {
    const w = mount(PromptBox, { props: { ...props(heroCopyEn.prompt), pressing: true } });
    expect(w.find('button').exists()).toBe(false);
    expect(w.find('.btn-shove').classes()).toContain('is-pressing');
  });
});
