<script setup lang="ts">
import type { HeroMockCopy } from '../content/types';
import type { Cue } from '../shared/composables/useTimeline';
import type { ChannelId, HeroFrame, HeroState } from './heroFrames';
import { computed, shallowRef, useTemplateRef, watch } from 'vue';
import { useInView } from '../shared/composables/useInView';
import { useReducedMotion } from '../shared/composables/useReducedMotion';
import { useTimeline } from '../shared/composables/useTimeline';
import { appHost } from '../site';
import AgentCard from './AgentCard.vue';
import ChannelPanel from './ChannelPanel.vue';
import { heroFrames } from './heroFrames';
import MockUrlBar from './MockUrlBar.vue';
import PromptBox from './PromptBox.vue';

const props = defineProps<{ copy: HeroMockCopy, frame?: HeroFrame }>();
const picked = defineModel<ChannelId | null>('picked', { default: null });

const state = shallowRef<HeroState>(heroFrames[props.frame ?? 'final']);
function set(next: Partial<HeroState>) {
  return () => {
    state.value = { ...state.value, ...next };
  };
}

const root = useTemplateRef<HTMLElement>('root');
const inView = useInView(root);
const reduced = useReducedMotion();
const pinned = computed(() => props.frame !== undefined);

const intro: Cue[] = [
  { at: 0, run: set(heroFrames.empty) },
  { at: 200, run: set({ typing: true }) },
  { at: 2300, run: set({ typing: false, typed: true, sendPressing: true }) },
  { at: 2600, run: set({ sendPressing: false, loading: true }) },
  { at: 3400, run: set({ loading: false, cardShown: true }) },
  { at: 3800, run: set({ rowsShown: true }) },
  { at: 4600, run: set({ publishPressing: true }) },
  { at: 5000, run: set({ publishPressing: false, published: true, tab: 'whatsapp' }) },
];

const channels: ChannelId[] = ['whatsapp', 'app', 'try'];
const loop: Cue[] = channels.flatMap((tab, i) => {
  const at = i * 3000;
  return [
    { at, run: set({ tab, askShown: false, approvedShown: false, answerShown: false, clearing: false }) },
    { at: at + 100, run: set({ askShown: true }) },
    { at: at + 500, run: set({ approvedShown: true }) },
    { at: at + 900, run: set({ answerShown: true }) },
    { at: at + 2900, run: set({ clearing: true }) },
  ];
});

const { running } = useTimeline({
  intro,
  introMs: 5000,
  loop,
  loopMs: 9000,
  inView: computed(() => inView.value && !pinned.value && picked.value === null),
  reduced,
  onReset: () => {
    if (!pinned.value) {
      state.value = heroFrames.final;
    }
  },
});

const tabs = computed(() => channels.map(id => ({ id, label: props.copy.tabs[id] })));
const shown = computed(() => (picked.value ? { ...heroFrames.final, tab: picked.value } : state.value));

watch(reduced, (on) => {
  if (!on) {
    picked.value = null;
  }
});
</script>

<template>
  <div ref="root" role="group" :aria-label="copy.alt" class="overflow-hidden rounded-t-box border-2 border-b-0 border-[var(--brutal-line)] bg-base-200 text-base-content">
    <MockUrlBar aria-hidden="true" class="bg-base-100" :host="appHost" path="/agents/new" />
    <div class="flex flex-col gap-4 p-4 lg:gap-6 lg:p-7">
      <PromptBox
        aria-hidden="true"
        :text="copy.prompt"
        :typing="shown.typing"
        :typed="shown.typed"
        :pressing="shown.sendPressing"
        :send-label="copy.send"
      />
      <div class="grid grid-cols-1 gap-4 lg:grid-cols-2 lg:gap-6">
        <div aria-hidden="true" class="relative">
          <span v-if="shown.loading" class="loading loading-dots loading-sm absolute top-4 left-4" />
          <AgentCard
            class="lg:min-h-[300px]"
            :name="copy.agent.name"
            :rows="copy.agent"
            :approved-label="copy.approved"
            :approved="shown.approvedShown"
            :publish-label="copy.publish"
            :version="copy.version"
            :live-label="copy.live"
            :shown="shown.cardShown"
            :rows-shown="shown.rowsShown"
            :published="shown.published"
            :pressing="shown.publishPressing"
            :animate="running"
          />
        </div>
        <ChannelPanel
          class="lg:min-h-[300px]"
          :tabs="tabs"
          :active="shown.tab"
          :badges="{ app: copy.appBadge, test: copy.testBadge }"
          :messages="{ ask: copy.ask, answer: copy.answer }"
          :shown="{ ask: shown.askShown, answer: shown.answerShown }"
          :clearing="shown.clearing"
          :ready="shown.published"
          :api-path="copy.apiPath"
          :animate="running"
          :tabs-label="copy.tabsLabel"
          @pick="picked = $event"
        />
      </div>
    </div>
  </div>
</template>
