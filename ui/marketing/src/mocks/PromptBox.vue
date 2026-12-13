<script setup lang="ts">
defineProps<{
  text: string,
  typing: boolean,
  typed: boolean,
  pressing: boolean,
  sendLabel: string,
}>();
</script>

<template>
  <div
    class="prompt-box flex min-h-14 items-center gap-3 rounded-box border-2 border-[var(--brutal-line)] bg-base-100 ps-4 pe-2 lg:h-16"
    :class="{ 'is-typing': typing }"
    :style="{ '--n': text.length }"
  >
    <p class="flex min-w-0 flex-1 items-center font-mono leading-snug">
      <span class="prompt-text block min-w-0 break-words text-xs sm:truncate lg:text-sm" :class="{ invisible: !typed && !typing }">{{ text }}</span><span class="motion-cursor animate-cursor-blink">|</span>
    </p>
    <span class="btn btn-primary btn-sm btn-shove shrink-0" :class="{ 'is-pressing': pressing }">{{ sendLabel }}</span>
  </div>
</template>
