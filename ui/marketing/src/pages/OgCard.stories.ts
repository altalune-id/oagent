import type { Meta, StoryObj } from '@storybook/vue3-vite';
import type { Locale } from '../site';
import { copy } from '../content';
import AgentBuildHero from '../mocks/AgentBuildHero.vue';

function card(locale: Locale): StoryObj {
  return {
    render: () => ({
      components: { AgentBuildHero },
      setup: () => ({ c: copy[locale], mark: 'oagent-mark.svg' }),
      template: `
        <div class="dot-grid grid h-[630px] w-[1200px] grid-cols-[1fr_auto] items-center gap-12 overflow-hidden bg-[var(--hero-bg)] px-16 text-[var(--hero-fg)]">
          <div>
            <p class="flex items-center gap-3 font-display text-3xl font-bold"><img :src="mark" alt="" class="size-10" />OAgent</p>
            <h1 class="mt-8 font-display text-[64px] leading-[0.95] font-bold tracking-[-0.04em]">
              {{ c.hero.prefix }}<br /><span class="phrase-highlight relative">{{ c.hero.phrases[0] }}</span>
            </h1>
          </div>
          <div class="origin-right scale-[0.9] text-base-content">
            <AgentBuildHero :copy="c.mocks.hero" frame="final" />
          </div>
        </div>`,
    }),
  };
}

const meta: Meta = { title: 'Page/OgCard', parameters: { layout: 'fullscreen' } };
export default meta;

export const En = card('en');
export const Id = card('id');
