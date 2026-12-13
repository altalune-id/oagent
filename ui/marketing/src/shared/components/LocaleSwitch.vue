<script setup lang="ts">
defineProps<{
  label: string,
  locales: { code: string, href: string, hreflang: string, name: string, current: boolean }[],
}>();
</script>

<template>
  <div role="group" :aria-label="label" class="join">
    <a
      v-for="l in locales"
      :key="l.code"
      :href="l.href"
      :hreflang="l.hreflang"
      :lang="l.hreflang"
      :title="l.name"
      :aria-current="l.current ? 'true' : undefined"
      class="btn btn-xs join-item min-w-9 font-semibold"
      :class="l.current ? 'btn-neutral' : 'btn-ghost border-base-300'"
    >{{ l.code }}</a>
  </div>
</template>
