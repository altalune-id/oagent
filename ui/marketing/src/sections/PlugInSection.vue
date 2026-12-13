<script setup lang="ts">
import type { SiteCopy } from '../content';
import { shallowRef } from 'vue';
import AiSetupSwitch from '../components/AiSetupSwitch.vue';
import NameRotator from '../components/NameRotator.vue';
import PlugInStory from '../components/PlugInStory.vue';
import StagePauseButton from '../shared/components/StagePauseButton.vue';
import { site } from '../site';
import SectionEyebrow from './SectionEyebrow.vue';

defineProps<{ copy: SiteCopy['plugIn'], copyBar: SiteCopy['copyBar'], mocks: SiteCopy['mocks']['steps'], pauseLabel: string, playLabel: string }>();

const frozen = shallowRef<number>();
</script>

<template>
  <section id="connect" class="section-y border-y-2 border-[var(--brutal-line)] bg-base-200">
    <div class="mx-auto max-w-6xl px-4 md:px-6">
      <div class="mb-[clamp(32px,4vw,48px)] grid grid-cols-1 gap-x-[clamp(24px,4vw,56px)] gap-y-4 lg:grid-cols-[minmax(0,7fr)_minmax(0,5fr)] lg:items-end">
        <div class="flex flex-col items-start gap-4">
          <SectionEyebrow :text="copy.eyebrow" />
          <h2 class="font-display text-display-2 font-bold text-balance">
            {{ copy.title }}
          </h2>
        </div>
        <div class="flex max-w-[520px] flex-col gap-2">
          <p class="text-lead opacity-80">
            {{ copy.line }}
          </p>
          <p class="text-lead opacity-80">
            {{ copy.ask }} <NameRotator :names="copy.names" />.
          </p>
        </div>
      </div>
      <div class="relative">
        <PlugInStory :steps="copy.steps" :frozen="frozen">
          <template #step-visual-1>
            <AiSetupSwitch
              :url="site.mcpUrl"
              :prompt="copyBar.value"
              :copied-label="copyBar.copied"
              :manual-hint="copyBar.manual"
              :setup="copy.setup"
              @engage="frozen = 0"
            />
          </template>
          <template #step-visual-2>
            <div data-mock="sign-in" aria-hidden="true" class="flex flex-col items-center gap-2 rounded-field border-2 border-[var(--brutal-line)] bg-base-100 p-4">
              <span class="font-display text-sm font-bold">OAgent</span>
              <span class="w-full rounded-field border-2 border-[var(--brutal-line)] bg-primary px-3 py-2 text-center text-sm font-semibold text-primary-content">{{ mocks.signIn }}</span>
            </div>
          </template>
          <template #step-visual-3>
            <div data-mock="chat" aria-hidden="true" class="chat chat-end rounded-field border-2 border-[var(--brutal-line)] bg-base-100 p-3">
              <div class="chat-bubble chat-bubble-primary text-sm">
                {{ mocks.ask }}
              </div>
            </div>
          </template>
        </PlugInStory>
        <StagePauseButton class="absolute top-3 right-3 z-10" :pause-label="pauseLabel" :play-label="playLabel" />
      </div>
    </div>
  </section>
</template>
