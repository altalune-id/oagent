<script setup lang="ts">
import type { KnowledgeMockCopy } from '../content/types';
import { useTemplateRef } from 'vue';
import { useInView } from '../shared/composables/useInView';

defineProps<{ copy: KnowledgeMockCopy }>();

const root = useTemplateRef<HTMLElement>('root');
useInView(root, { once: true });

const icons: Record<KnowledgeMockCopy['sources'][number]['kind'], string> = {
  url: 'M12 3a9 9 0 1 0 0 18 9 9 0 0 0 0-18zM3 12h18M12 3c2.5 2.7 2.5 15.3 0 18M12 3c-2.5 2.7-2.5 15.3 0 18',
  pdf: 'M6 3h9l4 4v14H6zM14 3v5h5M9 13h6M9 17h4',
  docx: 'M6 3h9l4 4v14H6zM14 3v5h5M9 12h6M9 15h6M9 18h6',
  text: 'M6 3h9l4 4v14H6zM14 3v5h5M9 13l2 2-2 2M13 17h2',
};
</script>

<template>
  <div ref="root" role="img" :aria-label="copy.alt">
    <ul aria-hidden="true" class="flex flex-col gap-2 rounded-box bg-base-100 p-4">
      <li
        v-for="(source, i) in copy.sources"
        :key="source.name"
        class="knowledge-row flex items-center gap-3 rounded-field border-2 border-[var(--brutal-line)] bg-base-100 px-3 py-2"
        :style="{ '--i': i }"
      >
        <svg viewBox="0 0 24 24" class="size-5 shrink-0" fill="none" stroke="currentColor" stroke-width="2" stroke-linejoin="round" stroke-linecap="round"><path :d="icons[source.kind]" /></svg>
        <span data-source-name class="min-w-0 flex-1 font-mono text-xs break-words sm:text-sm">{{ source.name }}</span>
        <span class="grid justify-items-end">
          <span class="knowledge-reading badge badge-sm col-start-1 row-start-1">{{ copy.reading }}</span>
          <span class="knowledge-ready badge badge-success badge-sm col-start-1 row-start-1">{{ copy.ready }}</span>
        </span>
      </li>
    </ul>
  </div>
</template>
