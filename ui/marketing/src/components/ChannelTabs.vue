<script setup lang="ts">
import type { ChannelId } from '../mocks/heroFrames';
import { rovingIndex } from './roving';

const props = defineProps<{
  tabs: { id: ChannelId, label: string }[],
  active: ChannelId,
  ready: boolean,
  label: string,
  idBase: string,
  panelId: string,
}>();

const emit = defineEmits<{ pick: [id: ChannelId] }>();

const icons: Record<ChannelId, string> = {
  whatsapp: 'M4 20l1.3-3.9A8 8 0 1 1 8 18.7L4 20z',
  app: 'M8 8l-4 4 4 4M16 8l4 4-4 4M13 6l-2 12',
  try: 'M7 5l12 7-12 7V5z',
};

function onFocusIn(event: FocusEvent) {
  const list = event.currentTarget as HTMLElement;
  if (!list.contains(event.relatedTarget as Node | null)) {
    emit('pick', props.active);
  }
}

function onKey(event: KeyboardEvent, index: number) {
  const next = rovingIndex(event.key, index, props.tabs.length);
  if (next === null) {
    return;
  }
  event.preventDefault();
  emit('pick', props.tabs[next]!.id);
  document.getElementById(`${props.idBase}-${props.tabs[next]!.id}`)?.focus();
}
</script>

<template>
  <div role="tablist" :aria-label="label" class="tabs tabs-box tabs-sm flex-nowrap" @focusin="onFocusIn">
    <button
      v-for="(tab, i) in tabs"
      :id="`${idBase}-${tab.id}`"
      :key="tab.id"
      type="button"
      role="tab"
      class="tab channel-tab min-h-[35px] flex-1 flex-nowrap gap-1.5 px-1 text-sm font-semibold whitespace-nowrap focus-visible:outline-2 focus-visible:outline-offset-2 focus-visible:outline-solid focus-visible:outline-base-content"
      :class="{ 'tab-active': ready && tab.id === active }"
      :aria-selected="tab.id === active ? 'true' : 'false'"
      :aria-controls="panelId"
      :tabindex="tab.id === active ? 0 : -1"
      @click="emit('pick', tab.id)"
      @keydown="onKey($event, i)"
    >
      <svg viewBox="0 0 24 24" class="size-4 shrink-0 sm:hidden" fill="none" stroke="currentColor" stroke-width="2" stroke-linejoin="round" stroke-linecap="round" aria-hidden="true"><path :d="icons[tab.id]" /></svg>
      <span class="sr-only sm:not-sr-only sm:whitespace-nowrap">{{ tab.label }}</span>
    </button>
  </div>
</template>
