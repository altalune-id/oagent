<script setup lang="ts">
import type { ApprovalMockCopy } from '../content/types';
import { computed, shallowRef, useTemplateRef } from 'vue';
import { useInView } from '../shared/composables/useInView';
import { useReducedMotion } from '../shared/composables/useReducedMotion';
import { useTimeline } from '../shared/composables/useTimeline';

type Frame = 'pending' | 'approved';

interface State {
  reply: boolean;
  stamp: boolean;
  clearing: boolean;
}

const props = defineProps<{ copy: ApprovalMockCopy, frame?: Frame }>();

const frames: Record<Frame, State> = {
  pending: { reply: false, stamp: false, clearing: false },
  approved: { reply: true, stamp: true, clearing: false },
};

const state = shallowRef<State>(frames[props.frame ?? 'approved']);
function set(next: Partial<State>) {
  return () => {
    state.value = { ...state.value, ...next };
  };
}

const root = useTemplateRef<HTMLElement>('root');
const inView = useInView(root);
const reduced = useReducedMotion();
const pinned = computed(() => props.frame !== undefined);

const { running } = useTimeline({
  loop: [
    { at: 0, run: set(frames.pending) },
    { at: 2000, run: set({ reply: true }) },
    { at: 2300, run: set({ stamp: true }) },
    { at: 5600, run: set({ clearing: true }) },
  ],
  loopMs: 6000,
  inView: computed(() => inView.value && !pinned.value),
  reduced,
  onReset: () => {
    if (!pinned.value) {
      state.value = frames.approved;
    }
  },
});
</script>

<template>
  <div ref="root" role="img" :aria-label="copy.alt" class="brutal shadow-pop flex min-h-[290px] flex-col justify-end bg-[var(--chat-bg)] p-[clamp(16px,2.4vw,24px)]">
    <div aria-hidden="true" class="flex flex-col gap-3">
      <div class="bubble grid w-full max-w-[420px] gap-3 self-start rounded-[12px_12px_12px_2px] border-2 border-[var(--brutal-line)] bg-base-100 px-4 py-3.5" :class="{ 'is-clearing': state.clearing }">
        <span class="text-lg/[1.35] font-semibold">{{ copy.preview }}</span>
        <div class="flex min-h-[34px] flex-wrap items-center justify-between gap-2.5">
          <span data-tool class="font-mono text-[13px] opacity-80">{{ copy.tool }}</span>
          <span
            v-if="state.stamp"
            class="approve-stamp inline-block -rotate-4 rounded-field border-2 border-[var(--brutal-line)] bg-accent px-3.5 py-1 text-lg font-bold text-accent-content shadow-[3px_3px_0_var(--brutal-shadow)]"
            :class="{ 'is-shown': running }"
          >{{ copy.approved }}</span>
          <span v-else data-ask class="rounded-field border-2 border-[var(--brutal-line)] px-2 py-0.5 text-[13px] font-semibold">{{ copy.askEvery }}</span>
        </div>
        <span class="text-sm opacity-80">{{ copy.replyPrompt }}</span>
      </div>
      <div
        data-reply
        class="bubble self-end rounded-[12px_12px_2px_12px] border-2 border-[var(--brutal-line)] bg-primary px-4.5 py-2 text-[17px] font-bold text-primary-content"
        :class="[{ invisible: !state.reply }, { 'is-shown': state.reply && running }, { 'is-clearing': state.clearing }]"
      >
        {{ copy.reply }}
      </div>
    </div>
  </div>
</template>
