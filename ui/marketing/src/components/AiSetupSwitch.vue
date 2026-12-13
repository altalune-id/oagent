<script setup lang="ts">
import { nextTick, onBeforeUnmount, onMounted, shallowRef, useId, useTemplateRef } from 'vue';
import { track } from '../shared/track';
import { AI_SETUP_OPEN } from './aiSetup';
import CopyPromptBar from './CopyPromptBar.vue';
import { rovingIndex } from './roving';

type Tab = 'chat' | 'coding';

const props = defineProps<{
  url: string,
  prompt: string,
  copiedLabel: string,
  manualHint: string,
  setup: {
    groupLabel: string,
    chat: { tab: string, body: string, copy: string, success: string, idle: string },
    coding: { tab: string, body: string, copy: string, success: string },
  },
}>();

const emit = defineEmits<{ engage: [] }>();

const order: Tab[] = ['chat', 'coding'];
const active = shallowRef<Tab>('chat');
const ids = { chat: useId(), coding: useId() };
const panelId = useId();
const root = useTemplateRef<HTMLElement>('root');
const firstLine = props.prompt.split('\n')[0];

function select(tab: Tab, focusTab = false) {
  if (tab !== active.value && tab === 'coding') {
    track('tab_coding_select');
  }
  active.value = tab;
  emit('engage');
  if (focusTab) {
    nextTick(() => root.value?.querySelector<HTMLElement>(`#${CSS.escape(ids[tab])}`)?.focus());
  }
}

function onKey(event: KeyboardEvent) {
  const next = rovingIndex(event.key, order.indexOf(active.value), order.length);
  if (next === null) {
    return;
  }
  event.preventDefault();
  select(order[next]!, true);
}

async function open() {
  select('chat');
  await nextTick();
  root.value?.querySelector<HTMLElement>('[data-copy]')?.focus({ preventScroll: true });
}

onMounted(() => window.addEventListener(AI_SETUP_OPEN, open));
onBeforeUnmount(() => window.removeEventListener(AI_SETUP_OPEN, open));
</script>

<template>
  <div ref="root" class="space-y-3">
    <div role="tablist" :aria-label="setup.groupLabel" class="tabs tabs-box tabs-sm w-full">
      <button
        v-for="tab in order"
        :id="ids[tab]"
        :key="tab"
        type="button"
        role="tab"
        class="tab flex-1"
        :class="active === tab && 'tab-active'"
        :aria-selected="active === tab ? 'true' : 'false'"
        :aria-controls="panelId"
        :tabindex="active === tab ? 0 : -1"
        @click="select(tab)"
        @keydown="onKey"
      >
        {{ setup[tab].tab }}
      </button>
    </div>
    <div :id="panelId" role="tabpanel" :aria-labelledby="ids[active]" class="space-y-3">
      <p class="text-sm">
        {{ setup[active].body }}
      </p>
      <p
        v-if="active === 'chat'"
        class="truncate rounded-field border border-base-300 bg-base-200 px-2 py-2 font-mono text-xs whitespace-nowrap sm:px-3 sm:text-sm lg:text-xs xl:text-sm"
      >
        {{ url }}
      </p>
      <p
        v-else
        class="truncate rounded-field border border-base-300 bg-base-200 px-3 py-2 font-mono text-sm"
      >
        {{ firstLine }}
      </p>
      <CopyPromptBar
        v-if="active === 'chat'"
        key="chat"
        :prompt="url"
        :copy-label="setup.chat.copy"
        :copied-label="copiedLabel"
        :manual-hint="manualHint"
        :hint="setup.chat.idle"
        :success-hint="setup.chat.success"
        @copied="track('copy_link_click')"
      />
      <CopyPromptBar
        v-else
        key="coding"
        :prompt="prompt"
        :copy-label="setup.coding.copy"
        :copied-label="copiedLabel"
        :manual-hint="manualHint"
        :success-hint="setup.coding.success"
        @copied="track('copy_prompt_click')"
      />
    </div>
  </div>
</template>
