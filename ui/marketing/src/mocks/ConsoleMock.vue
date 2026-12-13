<script setup lang="ts">
import type { ConsoleMockCopy, ConsoleVariant } from '../content/types';

defineProps<{ variant: ConsoleVariant, copy: ConsoleMockCopy }>();
</script>

<template>
  <div aria-hidden="true" class="flex flex-col gap-3 rounded-field border-2 border-[var(--brutal-line)] bg-base-100 p-3 text-sm">
    <p class="font-mono text-xs font-medium tracking-[0.1em] uppercase opacity-80">
      {{ copy[variant].title }}
    </p>
    <div v-if="variant === 'conversations'" class="flex flex-col gap-2">
      <div class="chat chat-start">
        <div class="chat-bubble chat-bubble-neutral">
          {{ copy.conversations.customer }}
        </div>
      </div>
      <p class="flex items-center gap-2 self-center rounded-full border-2 border-dashed border-[var(--brutal-line)] px-3 py-1 font-mono text-xs">
        <svg viewBox="0 0 24 24" class="size-3.5" fill="none" stroke="currentColor" stroke-width="2.5" stroke-linecap="round" stroke-linejoin="round"><path d="M5 12l5 5L20 7" /></svg>
        {{ copy.conversations.step }}
      </p>
      <div class="chat chat-end">
        <div class="chat-bubble chat-bubble-primary">
          {{ copy.conversations.agent }}
        </div>
      </div>
      <div class="chat chat-start">
        <div class="chat-bubble chat-bubble-neutral">
          {{ copy.conversations.thanks }}
        </div>
      </div>
    </div>
    <div v-else-if="variant === 'memory'" class="flex flex-col gap-3">
      <div class="flex items-center gap-2">
        <span class="brutal grid size-8 place-items-center bg-accent font-bold text-accent-content">{{ copy.memory.person.charAt(0) }}</span>
        <span class="font-semibold">{{ copy.memory.person }}</span>
        <span data-stamp class="badge badge-success badge-sm brutal ms-auto -rotate-4 whitespace-nowrap">{{ copy.memory.saved }}</span>
      </div>
      <ul class="flex flex-wrap gap-2">
        <li v-for="fact in copy.memory.facts" :key="fact" class="badge h-auto border-2 border-[var(--brutal-line)] bg-base-100 py-1">
          {{ fact }}
        </li>
      </ul>
    </div>
    <ul v-else-if="variant === 'tools'" class="flex flex-col gap-2">
      <li v-for="tool in copy.tools.items" :key="tool.name" class="flex items-center gap-2" :class="tool.approval ? 'flex-wrap gap-y-1' : 'flex-wrap'">
        <span
          class="relative inline-flex h-5 w-9 shrink-0 rounded-full border-2 border-[var(--brutal-line)]"
          :class="tool.on ? 'bg-primary' : 'bg-base-200'"
        >
          <span class="absolute top-0.5 size-3 rounded-full bg-[var(--brutal-line)]" :class="tool.on ? 'right-0.5' : 'left-0.5'" />
        </span>
        <span data-tool-name class="min-w-0 font-mono text-xs" :class="{ 'opacity-80': !tool.on }">{{ tool.name }}</span>
        <span class="badge badge-xs shrink-0 border-[var(--brutal-line)] font-mono">{{ tool.kind }}</span>
        <span v-if="tool.approval" class="badge badge-warning badge-xs shrink-0 whitespace-nowrap">{{ copy.tools.needsApproval }}</span>
      </li>
    </ul>
    <div v-else class="flex flex-col gap-2">
      <ul class="flex flex-col overflow-hidden rounded-field border-2 border-[var(--brutal-line)]">
        <li
          v-for="(provider, i) in copy.model.providers"
          :key="provider.name"
          data-provider
          class="flex flex-col items-start gap-0.5 px-3 py-2 sm:flex-row sm:items-center sm:justify-between sm:gap-2"
          :class="i === 0 ? 'bg-primary text-primary-content' : 'border-t-2 border-[var(--brutal-line)]'"
        >
          <span class="whitespace-nowrap">{{ provider.name }}</span>
          <span class="font-mono text-xs whitespace-nowrap">{{ provider.model }}</span>
        </li>
      </ul>
      <div class="flex flex-wrap items-center gap-2">
        <span class="text-xs font-semibold">{{ copy.model.keyLabel }}</span>
        <span data-key class="rounded-field border-2 border-[var(--brutal-line)] px-2 py-1 font-mono text-xs whitespace-nowrap">{{ copy.model.keyValue }}</span>
        <span class="badge badge-success badge-sm">{{ copy.model.keySet }}</span>
      </div>
    </div>
  </div>
</template>
