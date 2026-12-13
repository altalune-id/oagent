<script setup lang="ts">
import type { SiteCopy } from '../content';
import { useTemplateRef } from 'vue';
import ConsoleMock from '../mocks/ConsoleMock.vue';
import { useInView } from '../shared/composables/useInView';

defineProps<{ card: SiteCopy['console']['cards'][number], mocks: SiteCopy['mocks']['console'], index: number }>();

const root = useTemplateRef<HTMLElement>('root');
useInView(root, { once: true });

const fills = {
  conversations: 'bg-base-100 lg:col-span-2',
  memory: 'bg-primary text-primary-content',
  tools: 'bg-accent text-accent-content',
  model: 'bg-neutral text-neutral-content lg:col-span-2',
} as const;
</script>

<template>
  <article ref="root" class="reveal card brutal" :class="fills[card.variant]" :style="{ '--reveal-index': index }">
    <div class="card-body gap-4">
      <div class="text-base-content">
        <ConsoleMock :variant="card.variant" :copy="mocks" />
      </div>
      <h3 class="card-title text-xl/[1.5] font-bold">
        {{ card.title }}
      </h3>
      <p>{{ card.body }}</p>
    </div>
  </article>
</template>
