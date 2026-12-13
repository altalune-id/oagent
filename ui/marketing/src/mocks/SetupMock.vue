<script setup lang="ts">
import type { SiteCopy } from '../content';
import { computed, shallowRef, useTemplateRef } from 'vue';
import { useInView } from '../shared/composables/useInView';
import { useReducedMotion } from '../shared/composables/useReducedMotion';
import { useTimeline } from '../shared/composables/useTimeline';

interface State {
  warm: boolean;
  secondAsk: boolean;
  warmReply: boolean;
  version: number;
  pressing: boolean;
}

const props = defineProps<{ copy: SiteCopy['setup'] }>();

const start: State = { warm: false, secondAsk: false, warmReply: false, version: 0, pressing: false };
const end: State = { warm: true, secondAsk: true, warmReply: true, version: 2, pressing: false };

const state = shallowRef<State>(end);
function set(next: Partial<State>) {
  return () => {
    state.value = { ...state.value, ...next };
  };
}

const root = useTemplateRef<HTMLElement>('root');
const inView = useInView(root);
const reduced = useReducedMotion();

const { running } = useTimeline({
  loop: [
    { at: 0, run: set(start) },
    { at: 800, run: set({ warm: true, version: 1 }) },
    { at: 2400, run: set({ secondAsk: true }) },
    { at: 3000, run: set({ warmReply: true }) },
    { at: 4600, run: set({ pressing: true }) },
    { at: 4900, run: set({ pressing: false, version: 2 }) },
  ],
  loopMs: 9000,
  inView,
  reduced,
  onReset: () => {
    state.value = end;
  },
});

const persona = computed(() => (state.value.warm ? props.copy.personaAfter : props.copy.personaBefore));
</script>

<template>
  <div ref="root" role="img" :aria-label="copy.alt">
    <div aria-hidden="true" class="brutal shadow-pop grid grid-cols-1 gap-4 bg-base-100 p-4 text-sm md:grid-cols-2 lg:p-5">
      <div class="flex min-w-0 flex-col gap-3">
        <div class="flex flex-wrap items-center gap-2">
          <span class="font-display text-lg font-bold">{{ copy.agentName }}</span>
          <span :key="state.version" data-version class="badge badge-sm border-[var(--brutal-line)] font-mono" :class="[{ 'badge-success': state.version === 2 }, { 'card-row is-shown': running }]" style="--i: 0">{{ copy.versions[state.version] }}</span>
          <span data-publish class="btn btn-primary btn-sm btn-shove ms-auto" :class="{ 'is-pressing': state.pressing }">{{ copy.publish }}</span>
        </div>
        <div class="flex flex-col gap-1">
          <span class="font-mono text-xs font-medium tracking-[0.1em] uppercase opacity-80">{{ copy.labels.identity }}</span>
          <p class="rounded-field border-2 border-[var(--brutal-line)] px-3 py-2">
            {{ copy.identity }}
          </p>
        </div>
        <div class="flex flex-col gap-1">
          <span class="font-mono text-xs font-medium tracking-[0.1em] uppercase opacity-80">{{ copy.labels.persona }}</span>
          <p class="grid rounded-field border-2 border-[var(--brutal-line)] bg-primary/15 px-3 py-2">
            <span class="invisible col-start-1 row-start-1">{{ copy.personaBefore }}</span>
            <span class="invisible col-start-1 row-start-1">{{ copy.personaAfter }}</span>
            <span :key="persona" data-persona class="col-start-1 row-start-1" :class="{ 'panel-swap': running }">{{ persona }}</span>
          </p>
        </div>
        <div class="flex flex-col gap-1">
          <span class="font-mono text-xs font-medium tracking-[0.1em] uppercase opacity-80">{{ copy.labels.instructions }}</span>
          <ul class="list-inside list-disc rounded-field border-2 border-[var(--brutal-line)] px-3 py-2">
            <li v-for="rule in copy.instructions" :key="rule">
              {{ rule }}
            </li>
          </ul>
        </div>
      </div>
      <div class="flex flex-col gap-2 rounded-field bg-base-200 p-3">
        <div class="flex items-center justify-between gap-2">
          <span class="font-semibold">{{ copy.labels.tryIt }}</span>
          <span class="badge badge-xs badge-info">{{ copy.labels.draft }}</span>
        </div>
        <div class="chat chat-end">
          <div data-ask class="chat-bubble">
            {{ copy.customer }}
          </div>
        </div>
        <div data-reply-v1 class="chat chat-start">
          <div class="chat-header font-mono text-xs opacity-80">
            {{ copy.labels.v1 }}
          </div>
          <div class="chat-bubble">
            {{ copy.replyBefore }}
          </div>
        </div>
        <div class="chat chat-end">
          <div data-ask class="chat-bubble" :class="[{ invisible: !state.secondAsk }, { 'is-shown': running && state.secondAsk }]">
            {{ copy.customer }}
          </div>
        </div>
        <div data-reply-v2 class="chat chat-start">
          <div class="chat-header font-mono text-xs opacity-80" :class="{ invisible: !state.warmReply }">
            {{ copy.labels.v2 }}
          </div>
          <div data-reply class="chat-bubble chat-bubble-primary" :class="[{ invisible: !state.warmReply }, { 'is-shown': running && state.warmReply }]">
            {{ copy.replyAfter }}
          </div>
        </div>
      </div>
    </div>
  </div>
</template>
