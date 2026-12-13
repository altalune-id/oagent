<script setup lang="ts">
import type { SiteCopy } from '../content';
import ApprovalMock from '../mocks/ApprovalMock.vue';
import SpendCapMeter from '../mocks/SpendCapMeter.vue';
import StagePauseButton from '../shared/components/StagePauseButton.vue';
import SectionEyebrow from './SectionEyebrow.vue';

defineProps<{ copy: SiteCopy['control'], mocks: SiteCopy['mocks'], pauseLabel: string, playLabel: string }>();
</script>

<template>
  <section id="control" class="section-y border-y-2 border-[var(--brutal-line)] bg-base-200">
    <div class="mx-auto max-w-6xl px-4 md:px-6">
      <div class="flex flex-wrap items-end justify-between gap-x-10 gap-y-4">
        <div class="flex flex-col items-start gap-4">
          <SectionEyebrow :text="copy.eyebrow" />
          <h2 class="font-display text-[length:clamp(2.25rem,5.2vw,4.5rem)] leading-none font-bold tracking-[-0.04em] text-balance">
            {{ copy.title }}
          </h2>
        </div>
        <StagePauseButton :pause-label="pauseLabel" :play-label="playLabel" />
      </div>
      <div class="mt-[clamp(32px,4vw,48px)] grid grid-cols-1 gap-[clamp(20px,3vw,32px)] md:grid-cols-2">
        <article class="grid content-start gap-5">
          <ApprovalMock :copy="mocks.approval" />
          <div>
            <h3 class="text-2xl/[1.5] font-bold tracking-[-0.02em]">
              {{ copy.approvals.title }}
            </h3>
            <p class="mt-2 max-w-[540px] opacity-80">
              {{ copy.approvals.body }}
            </p>
          </div>
        </article>
        <article class="grid content-start gap-5">
          <SpendCapMeter :copy="mocks.spend" />
          <div>
            <h3 class="text-2xl/[1.5] font-bold tracking-[-0.02em]">
              {{ copy.spend.title }}
            </h3>
            <p class="mt-2 max-w-[540px] opacity-80">
              {{ copy.spend.body }}
            </p>
          </div>
        </article>
      </div>
    </div>
  </section>
</template>
