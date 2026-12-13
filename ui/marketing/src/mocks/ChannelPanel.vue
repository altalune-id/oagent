<script setup lang="ts">
import type { ChannelId } from './heroFrames';
import { computed, useId } from 'vue';
import ChannelTabs from '../components/ChannelTabs.vue';
import { appHost } from '../site';
import { apiJson } from './apiJson';
import MockUrlBar from './MockUrlBar.vue';

const props = defineProps<{
  tabs: { id: ChannelId, label: string }[],
  active: ChannelId,
  badges: { app: string, test: string },
  messages: { ask: string, answer: string },
  shown: { ask: boolean, answer: boolean },
  clearing: boolean,
  ready?: boolean,
  apiPath?: string,
  animate?: boolean,
  tabsLabel: string,
}>();

const emit = defineEmits<{ pick: [id: ChannelId] }>();

const idBase = useId();
const panelId = useId();
const activeLabel = computed(() => props.tabs.find(tab => tab.id === props.active)?.label ?? '');

const urlPath = computed(() => (props.apiPath ?? '').replace(/^\w+ /, ''));

const panelClass = computed(() => ({
  whatsapp: 'bg-neutral text-neutral-content',
  app: 'border-2 border-[var(--brutal-line)] bg-base-100',
  try: 'bg-base-200',
}[props.active]));
</script>

<template>
  <div
    class="flex flex-col gap-3 rounded-box p-3"
    :class="ready === false ? 'border-2 border-dashed border-[var(--brutal-line)] opacity-80' : 'brutal bg-base-100'"
  >
    <ChannelTabs
      :tabs="tabs"
      :active="active"
      :ready="ready !== false"
      :label="tabsLabel"
      :id-base="idBase"
      :panel-id="panelId"
      @pick="emit('pick', $event)"
    />
    <div :id="panelId" role="tabpanel" :aria-labelledby="`${idBase}-${active}`">
      <div role="img" :aria-label="`${activeLabel}: ${messages.ask} ${messages.answer}`">
        <div
          :key="active"
          data-pane
          aria-hidden="true"
          class="flex flex-col overflow-hidden rounded-field"
          :class="[panelClass, { 'panel-swap': animate }]"
        >
          <template v-if="active === 'app'">
            <MockUrlBar :host="appHost" :path="urlPath" :badge="badges.app" />
            <div class="flex flex-col gap-2 p-3 font-mono text-[11px] leading-snug">
              <pre class="card-row rounded-field bg-base-200 px-2 py-1.5 whitespace-pre-wrap [overflow-wrap:anywhere]" :class="[{ invisible: !shown.ask || clearing }, { 'is-shown': shown.ask && animate }]" style="--i: 0" v-text="apiJson('message', messages.ask)" />
              <pre class="card-row rounded-field bg-primary px-2 py-1.5 whitespace-pre-wrap text-primary-content [overflow-wrap:anywhere]" :class="[{ invisible: !shown.answer || clearing }, { 'is-shown': shown.answer && animate }]" style="--i: 0" v-text="apiJson('reply', messages.answer)" />
            </div>
          </template>
          <template v-else>
            <div v-if="active === 'try'" class="flex justify-end px-3 pt-2">
              <span class="badge badge-xs badge-info">{{ badges.test }}</span>
            </div>
            <div class="flex flex-col p-2 text-sm">
              <div class="chat chat-start">
                <div
                  class="chat-bubble"
                  :class="[{ invisible: !shown.ask }, { 'is-shown': shown.ask && animate }, { 'is-clearing': clearing }]"
                >
                  {{ messages.ask }}
                </div>
              </div>
              <div class="chat chat-end">
                <div
                  class="chat-bubble chat-bubble-primary"
                  :class="[{ invisible: !shown.answer }, { 'is-shown': shown.answer && animate }, { 'is-clearing': clearing }]"
                >
                  {{ messages.answer }}
                </div>
              </div>
            </div>
          </template>
        </div>
      </div>
    </div>
  </div>
</template>
