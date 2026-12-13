<script setup lang="ts">
import type { SiteCopy } from '../content';
import { site } from '../site';

defineProps<{ copy: SiteCopy['finalCta'] }>();
</script>

<template>
  <section id="get-started" class="dot-grid border-t-2 border-[var(--brutal-line)] bg-[var(--hero-bg)] text-[var(--hero-fg)]">
    <div class="mx-auto flex max-w-6xl flex-wrap items-end justify-between gap-x-12 gap-y-7 px-4 py-[clamp(3.5rem,8vw,6.5rem)] md:px-6">
      <h2 class="max-w-[860px] font-display text-[length:clamp(2.5rem,6.4vw,5.5rem)] leading-[0.98] font-bold tracking-[-0.04em] text-balance">
        {{ copy.title }}
      </h2>
      <div class="flex flex-col gap-4 sm:flex-row">
        <a class="btn btn-primary btn-shove" :href="site.loginUrl">{{ copy.cta }}</a>
        <a class="btn btn-shove bg-base-100 text-base-content" :href="site.githubUrl">{{ copy.github }}</a>
      </div>
    </div>
  </section>
</template>
