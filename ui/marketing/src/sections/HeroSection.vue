<script setup lang="ts">
import type { SiteCopy } from '../content';
import type { ChannelId } from '../mocks/heroFrames';
import { shallowRef } from 'vue';
import { requestAiSetup } from '../components/aiSetup';
import { jumpTo } from '../components/jump';
import PhraseRotator from '../components/PhraseRotator.vue';
import AgentBuildHero from '../mocks/AgentBuildHero.vue';
import StagePauseButton from '../shared/components/StagePauseButton.vue';
import { site } from '../site';

defineProps<{
  copy: SiteCopy['hero'],
  mocks: SiteCopy['mocks']['hero'],
  pauseLabel: string,
  playLabel: string,
}>();

const picked = shallowRef<ChannelId | null>(null);

function focusCopy(event: MouseEvent) {
  jumpTo(event, 'connect');
  picked.value = 'whatsapp';
  requestAiSetup();
}
</script>

<template>
  <section id="top" class="dot-grid -mt-20 border-b-2 border-[var(--brutal-line)] bg-[var(--hero-bg)] pt-36 pb-0 text-[var(--hero-fg)]">
    <div class="mx-auto max-w-6xl px-4 md:px-6">
      <div class="min-w-0">
        <p class="badge badge-lg brutal bg-base-100 font-mono text-eyebrow font-semibold tracking-normal text-base-content">
          {{ copy.eyebrow }}
        </p>
        <h1 class="mt-6 font-display text-display-1 font-bold max-sm:text-[length:clamp(2.25rem,10.5vw,2.75rem)]/[0.95]">
          {{ copy.prefix }}<br>
          <PhraseRotator :phrases="copy.phrases" />
        </h1>
        <span class="sr-only">{{ copy.phrases.slice(1).join(', ') }}</span>
      </div>
      <div class="mt-7 grid gap-6 lg:grid-cols-[minmax(0,7fr)_minmax(0,5fr)] lg:items-end lg:gap-x-12">
        <p class="max-w-[600px] text-[length:clamp(1.125rem,1.6vw,1.3125rem)]/[1.5]">
          {{ copy.sub }}
        </p>
        <div class="flex flex-col gap-4 sm:flex-row lg:justify-end">
          <a class="btn btn-primary btn-shove" :href="site.loginUrl">{{ copy.primaryCta }}</a>
          <a class="btn btn-shove bg-base-100 text-base-content" href="#connect" @click="focusCopy">{{ copy.secondaryCta }}</a>
        </div>
      </div>
      <div class="relative mt-14 -mb-0.5 lg:mt-16">
        <AgentBuildHero v-model:picked="picked" :copy="mocks" />
        <StagePauseButton class="absolute -top-11 right-0 z-10" :pause-label="pauseLabel" :play-label="playLabel" />
      </div>
    </div>
  </section>
</template>
