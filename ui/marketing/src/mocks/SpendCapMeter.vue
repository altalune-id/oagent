<script setup lang="ts">
import type { SpendCapCopy } from '../content/types';
import { computed, shallowRef, useTemplateRef } from 'vue';
import { useInView } from '../shared/composables/useInView';
import { useReducedMotion } from '../shared/composables/useReducedMotion';
import { useTimeline } from '../shared/composables/useTimeline';

type Frame = 'start' | 'capped';

interface State {
  filled: boolean;
  filling: boolean;
  capped: boolean;
}

const props = withDefaults(defineProps<{ copy: SpendCapCopy, toPercent?: number, frame?: Frame }>(), { toPercent: 100 });

const frames: Record<Frame, State> = {
  start: { filled: false, filling: false, capped: false },
  capped: { filled: true, filling: false, capped: true },
};

const state = shallowRef<State>(frames[props.frame ?? 'capped']);
function set(next: State) {
  return () => {
    state.value = next;
  };
}

const [spent, cap] = props.copy.amount.split(' / ');

const root = useTemplateRef<HTMLElement>('root');
const inView = useInView(root);
const reduced = useReducedMotion();
const pinned = computed(() => props.frame !== undefined);

useTimeline({
  loop: [
    { at: 0, run: set({ filled: true, filling: true, capped: false }) },
    { at: 1700, run: set({ filled: true, filling: true, capped: true }) },
    { at: 5600, run: set(frames.start) },
  ],
  loopMs: 6000,
  inView: computed(() => inView.value && !pinned.value),
  reduced,
  onReset: () => {
    if (!pinned.value) {
      state.value = frames.capped;
    }
  },
});
</script>

<template>
  <div ref="root" role="img" :aria-label="copy.alt" class="brutal shadow-pop flex min-h-[290px] flex-col justify-between gap-6 bg-base-100 p-[clamp(18px,2.6vw,28px)]">
    <div aria-hidden="true" class="flex min-h-[30px] flex-wrap items-center justify-between gap-3">
      <span class="text-[15px] font-semibold opacity-80">{{ copy.label }}</span>
      <span v-if="state.capped" data-limit class="rounded-field border-2 border-[var(--brutal-line)] bg-primary px-2.5 py-0.5 text-[13px] font-bold text-primary-content">{{ copy.limitReached }}</span>
    </div>
    <div aria-hidden="true" data-amount class="font-mono text-[length:clamp(2.5rem,6vw,4.5rem)] leading-none font-bold tracking-[-0.04em]">
      {{ spent }} <span class="text-[0.5em] opacity-70">/ {{ cap }}</span>
    </div>
    <div aria-hidden="true" class="h-[26px] overflow-hidden rounded-field border-2 border-[var(--brutal-line)] bg-base-200">
      <div
        class="spend-fill h-full bg-primary"
        :class="{ 'is-running': state.filling }"
        :style="{ '--to': `${toPercent}%`, 'width': state.filled ? 'var(--to)' : '0' }"
      />
    </div>
  </div>
</template>
