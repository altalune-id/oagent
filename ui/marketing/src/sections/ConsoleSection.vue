<script setup lang="ts">
import type { SiteCopy } from '../content';
import ConsoleCard from './ConsoleCard.vue';
import SectionEyebrow from './SectionEyebrow.vue';

defineProps<{ copy: SiteCopy['console'], mocks: SiteCopy['mocks']['console'] }>();
</script>

<template>
  <section id="console" class="section-y">
    <div class="mx-auto max-w-6xl px-4 md:px-6">
      <div class="mb-[clamp(32px,4vw,48px)] flex flex-col items-start gap-4">
        <SectionEyebrow :text="copy.eyebrow" />
        <h2 class="font-display text-display-2 font-bold">
          {{ copy.title }}
        </h2>
      </div>
      <div class="grid grid-cols-1 gap-6 md:grid-cols-2 lg:grid-cols-3">
        <ConsoleCard v-for="(card, i) in copy.cards" :key="card.variant" :card="card" :mocks="mocks" :index="i" />
      </div>
    </div>
  </section>
</template>
