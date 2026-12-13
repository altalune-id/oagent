<script setup lang="ts">
defineProps<{
  eyebrow?: string,
  title: string,
  body: string,
  bullets?: string[],
  image?: { src: string, alt: string, width: number, height: number },
  reverse?: boolean,
}>();

defineSlots<{ visual?: () => unknown }>();
</script>

<template>
  <div class="grid grid-cols-1 items-center gap-10 lg:grid-cols-12 lg:gap-16">
    <div class="lg:col-span-5">
      <p
        v-if="eyebrow"
        class="badge badge-outline badge-primary mb-4 text-eyebrow font-semibold uppercase"
      >
        {{ eyebrow }}
      </p>
      <h2 class="font-display text-[length:clamp(1.875rem,3.6vw,2.875rem)] leading-[1.05] font-bold tracking-[-0.03em] text-balance">
        {{ title }}
      </h2>
      <p class="mt-4 text-lead opacity-80">
        {{ body }}
      </p>
      <ul v-if="bullets?.length" class="mt-6 space-y-2">
        <li v-for="bullet in bullets" :key="bullet" class="flex gap-2">
          <svg
            class="mt-1 size-4 shrink-0 text-primary"
            viewBox="0 0 24 24"
            fill="none"
            stroke="currentColor"
            stroke-width="3"
            aria-hidden="true"
          >
            <path d="M5 12l5 5L20 7" />
          </svg>
          {{ bullet }}
        </li>
      </ul>
    </div>
    <div data-visual class="lg:col-span-7" :class="reverse && 'lg:order-first'">
      <div class="mockup-browser border border-base-300 bg-base-200 shadow-card">
        <div class="mockup-browser-toolbar" />
        <div class="bg-base-100">
          <slot name="visual">
            <img
              v-if="image"
              :src="image.src"
              :alt="image.alt"
              :width="image.width"
              :height="image.height"
              class="h-auto w-full"
              loading="lazy"
            >
          </slot>
        </div>
      </div>
    </div>
  </div>
</template>
