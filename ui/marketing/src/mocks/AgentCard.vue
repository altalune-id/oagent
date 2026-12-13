<script setup lang="ts">
import { computed } from 'vue';

const props = defineProps<{
  name: string,
  rows: { knowledge: string, tool: string, needsApproval: string, maxCost: string, maxCostValue: string },
  approvedLabel: string,
  approved: boolean,
  publishLabel: string,
  version: string,
  liveLabel: string,
  shown: boolean,
  rowsShown: boolean,
  published: boolean,
  pressing: boolean,
  animate: boolean,
}>();

const row = computed(() => [{ invisible: !props.rowsShown }, { 'is-shown': props.rowsShown && props.animate }]);
</script>

<template>
  <div
    class="agent-card rounded-box bg-base-100 p-4"
    :class="shown ? ['is-solid', 'brutal', { 'is-shown': animate }] : 'border-2 border-dashed border-[var(--brutal-line)] opacity-80'"
  >
    <div class="flex flex-col gap-3" :class="{ invisible: !shown }">
      <div class="card-row flex items-center gap-3" :class="row" style="--i: 0">
        <span class="brutal grid size-12 shrink-0 place-items-center bg-primary text-primary-content">
          <svg viewBox="0 0 24 24" class="size-6" fill="none" stroke="currentColor" stroke-width="2"><rect x="4" y="7" width="16" height="12" rx="3" /><path d="M12 3v4M9 12h.01M15 12h.01M9 16h6" /></svg>
        </span>
        <span class="font-display text-lg leading-tight font-bold">{{ name }}</span>
      </div>
      <ul class="flex flex-col gap-2 text-sm">
        <li class="card-row flex flex-wrap items-center gap-2" :class="row" style="--i: 1">
          <span class="badge badge-sm border-[var(--brutal-line)] font-mono">{{ rows.knowledge }}</span>
        </li>
        <li class="card-row flex flex-nowrap items-center gap-2" :class="row" style="--i: 2">
          <span>{{ rows.tool }}</span>
          <span
            v-if="approved"
            data-approved
            class="approve-stamp badge badge-success badge-sm brutal -rotate-4 whitespace-nowrap"
            :class="{ 'is-shown': animate }"
          >{{ approvedLabel }}</span>
          <span v-else class="badge badge-warning badge-sm whitespace-nowrap">{{ rows.needsApproval }}</span>
        </li>
        <li class="card-row flex flex-wrap items-center gap-2" :class="row" style="--i: 3">
          <span>{{ rows.maxCost }}</span>
          <span data-max-cost class="badge badge-sm border-[var(--brutal-line)] font-mono">{{ rows.maxCostValue }}</span>
        </li>
      </ul>
      <div class="card-row flex flex-wrap items-center gap-2" :class="row" style="--i: 4">
        <span class="btn btn-primary btn-sm btn-shove" :class="{ 'is-pressing': pressing }">{{ publishLabel }}</span>
        <template v-if="published">
          <span class="badge badge-sm border-[var(--brutal-line)] font-mono">{{ version }}</span>
          <span data-live class="approve-stamp badge badge-success badge-sm brutal -rotate-4 gap-1.5" :class="{ 'is-shown': animate }">
            <span class="relative inline-flex size-1.5">
              <span class="absolute inset-0 animate-live-dot rounded-full bg-current" />
              <span class="relative size-1.5 rounded-full bg-current" />
            </span>
            {{ liveLabel }}
          </span>
        </template>
      </div>
    </div>
  </div>
</template>
