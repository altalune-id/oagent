<script setup lang="ts">
defineProps<{
  apps: { name: string, href: string }[],
  legal: { label: string, href: string }[],
  resources: { label: string, href: string }[],
  tagline: string,
  copyright: string,
  note?: string,
  localeHref: string,
  localeLabel: string,
  columnTitles: { apps: string, legal: string, resources: string },
}>();

defineSlots<{ brand?: () => unknown }>();
</script>

<template>
  <footer class="border-t border-base-300 bg-base-200">
    <div class="mx-auto max-w-6xl px-4 py-16 md:px-6">
      <div class="footer grid-cols-2 gap-8 sm:footer-horizontal sm:grid-cols-none">
        <aside class="col-span-2 max-w-xs sm:col-span-1">
          <slot name="brand" />
          <p class="opacity-80">
            {{ tagline }}
          </p>
        </aside>
        <nav>
          <h2 class="footer-title opacity-70">
            {{ columnTitles.apps }}
          </h2>
          <a v-for="app in apps" :key="app.href" :href="app.href" class="link link-hover">{{
            app.name
          }}</a>
        </nav>
        <nav>
          <h2 class="footer-title opacity-70">
            {{ columnTitles.legal }}
          </h2>
          <a v-for="item in legal" :key="item.href" :href="item.href" class="link link-hover">{{
            item.label
          }}</a>
        </nav>
        <nav>
          <h2 class="footer-title opacity-70">
            {{ columnTitles.resources }}
          </h2>
          <a v-for="item in resources" :key="item.href" :href="item.href" class="link link-hover">{{
            item.label
          }}</a>
        </nav>
      </div>
      <div
        class="mt-10 flex flex-wrap items-center justify-between gap-4 border-t border-base-300 pt-6 text-sm"
      >
        <p>{{ copyright }}</p>
        <p v-if="note" data-note class="text-base-content/80">
          {{ note }}
        </p>
        <a :href="localeHref" class="link link-hover">{{ localeLabel }}</a>
      </div>
    </div>
  </footer>
</template>
