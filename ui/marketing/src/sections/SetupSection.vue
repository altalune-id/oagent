<script setup lang="ts">
import type { SiteCopy } from '../content';
import { computed } from 'vue';
import { requestAiSetup } from '../components/aiSetup';
import FeatureBlock from '../components/FeatureBlock.vue';
import { jumpTo } from '../components/jump';
import KnowledgeMock from '../mocks/KnowledgeMock.vue';
import SetupMock from '../mocks/SetupMock.vue';
import StagePauseButton from '../shared/components/StagePauseButton.vue';
import SectionEyebrow from './SectionEyebrow.vue';

const props = defineProps<{
  copy: SiteCopy['setup'],
  knowledge: SiteCopy['knowledge'],
  knowledgeMock: SiteCopy['mocks']['knowledge'],
  pauseLabel: string,
  playLabel: string,
}>();

function openAiSetup(event: MouseEvent) {
  jumpTo(event, 'connect');
  requestAiSetup();
}

const optionalHead = computed(() => props.copy.optional.split(' ').slice(0, -1).join(' '));
const optionalTail = computed(() => props.copy.optional.split(' ').at(-1));
</script>

<template>
  <section id="setup" class="section-y">
    <div class="mx-auto max-w-6xl px-4 md:px-6">
      <div class="grid grid-cols-1 items-center gap-[clamp(28px,4vw,56px)] lg:grid-cols-[minmax(0,5fr)_minmax(0,7fr)]">
        <div class="flex max-w-[480px] flex-col items-start gap-4">
          <SectionEyebrow :text="copy.eyebrow" />
          <h2 class="font-display text-display-2 font-bold text-balance">
            {{ copy.title }}
          </h2>
          <p class="text-lead opacity-80">
            {{ copy.line }}
          </p>
          <a class="link font-semibold" href="#connect" @click="openAiSetup">{{ optionalHead }} <span class="whitespace-nowrap">{{ optionalTail }} <span aria-hidden="true">→</span></span></a>
        </div>
        <div class="relative mt-10 min-w-0 lg:mt-0">
          <SetupMock :copy="copy" />
          <StagePauseButton class="absolute -top-10 right-0 z-10 lg:-top-3 lg:-right-3" :pause-label="pauseLabel" :play-label="playLabel" />
        </div>
      </div>
      <div id="knowledge" class="mt-[clamp(56px,7vw,96px)]">
        <SectionEyebrow class="mb-4" :text="knowledge.eyebrow" />
        <FeatureBlock :title="knowledge.title" :body="knowledge.body">
          <template #visual>
            <KnowledgeMock :copy="knowledgeMock" />
          </template>
        </FeatureBlock>
      </div>
    </div>
  </section>
</template>
