<script setup lang="ts">
defineProps<{ host: string, path: string, badge?: string }>();
</script>

<template>
  <div class="flex h-8 flex-nowrap items-center gap-2 overflow-hidden border-b-2 border-[var(--brutal-line)] px-3 whitespace-nowrap">
    <span class="flex shrink-0 gap-1"><span class="size-2 rounded-full bg-base-300" /><span class="size-2 rounded-full bg-base-300" /><span class="size-2 rounded-full bg-base-300" /></span>
    <span class="min-w-0 flex-1 rounded-full bg-base-200 px-2 font-mono text-[11px] leading-5">
      <span data-url="host" class="block truncate sm:hidden">{{ host }}</span>
      <span data-url="full" class="hidden truncate sm:block">{{ host }}{{ path }}</span>
    </span>
    <span v-if="badge" class="badge badge-xs shrink-0 border-[var(--brutal-line)] font-mono">{{ badge }}</span>
  </div>
</template>
