<script setup lang="ts">
defineProps<{ eyebrow?: string, title: string, items: { q: string, a: string }[] }>();

defineSlots<Record<`item-${number}`, (() => unknown) | undefined>>();
</script>

<template>
  <div class="grid grid-cols-1 items-start gap-[clamp(24px,4vw,64px)] lg:grid-cols-[minmax(0,1fr)_minmax(0,2fr)]">
    <div class="flex flex-col items-start gap-4">
      <p v-if="eyebrow" class="font-mono text-eyebrow font-semibold uppercase">
        {{ eyebrow }}
      </p>
      <h2 class="font-display text-display-2 font-bold">
        {{ title }}
      </h2>
    </div>
    <div class="join join-vertical w-full bg-base-100">
      <details
        v-for="(item, i) in items"
        :id="`faq-${i + 1}`"
        :key="item.q"
        class="collapse collapse-plus join-item scroll-mt-24 border border-base-300"
      >
        <summary class="collapse-title text-lg font-semibold">
          {{ item.q }}
        </summary>
        <div class="collapse-content">
          <slot :name="`item-${i + 1}`">
            <p>{{ item.a }}</p>
          </slot>
        </div>
      </details>
    </div>
  </div>
</template>
