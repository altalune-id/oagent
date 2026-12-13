<script setup lang="ts">
import type { SiteCopy } from '../content';
import { site } from '../site';
import SectionEyebrow from './SectionEyebrow.vue';

defineProps<{ copy: SiteCopy['openSource'], pricing: SiteCopy['pricing'] }>();
</script>

<template>
  <section id="open-source" class="section-y border-y-2 border-[var(--brutal-line)] bg-base-200">
    <div class="mx-auto max-w-6xl px-4 md:px-6">
      <div class="mb-[clamp(32px,4vw,48px)] flex max-w-[900px] flex-col items-start gap-4">
        <SectionEyebrow :text="copy.eyebrow" />
        <h2 class="font-display text-[length:clamp(1.875rem,3.8vw,3.125rem)] leading-[1.05] font-bold tracking-[-0.035em] text-balance">
          {{ copy.title }}
        </h2>
      </div>
      <div class="grid grid-cols-1 gap-6 md:grid-cols-2">
        <article data-cloud class="card brutal bg-primary text-primary-content">
          <div class="card-body items-start justify-between gap-4">
            <h3 class="card-title text-2xl/[1.5] font-bold tracking-[-0.02em]">
              {{ copy.cloud.title }}
            </h3>
            <p class="grow-0">
              {{ copy.cloud.body }}
            </p>
            <ul class="flex flex-col gap-2">
              <li v-for="point in copy.cloud.points" :key="point" class="flex items-center gap-2 font-semibold">
                <svg viewBox="0 0 24 24" class="size-4 shrink-0" fill="none" stroke="currentColor" stroke-width="3" aria-hidden="true"><path d="M5 12l5 5L20 7" /></svg>
                {{ point }}
              </li>
            </ul>
            <a class="btn btn-shove bg-base-100 text-base-content" :href="site.loginUrl">{{ copy.cloud.cta }}</a>
          </div>
        </article>
        <article class="card brutal bg-neutral text-neutral-content">
          <div class="card-body items-start gap-4">
            <h3 class="card-title text-2xl/[1.5] font-bold tracking-[-0.02em]">
              {{ copy.selfHost.title }}
            </h3>
            <p>{{ copy.selfHost.body }}</p>
            <ul class="flex w-full flex-col gap-2">
              <li v-for="option in copy.selfHost.options" :key="option.name">
                <a class="link flex flex-wrap items-baseline gap-x-2 font-semibold" :href="option.href">
                  {{ option.name }}
                  <span class="font-mono text-xs font-normal break-words opacity-80">{{ option.detail }}</span>
                </a>
              </li>
            </ul>
            <p class="text-sm opacity-80">
              {{ copy.selfHost.stack }}
            </p>
            <a class="btn btn-primary btn-shove" :href="site.githubUrl">{{ copy.selfHost.cta }}</a>
          </div>
        </article>
      </div>
      <div id="pricing" class="mt-6 grid gap-2 rounded-box border-2 border-[var(--brutal-line)] bg-base-100 py-5 md:grid-cols-2 md:items-center md:gap-x-7">
        <p class="px-6 text-lead font-semibold">
          {{ pricing.body }}
        </p>
        <p class="px-6 text-sm opacity-80">
          {{ pricing.note }}
        </p>
      </div>
    </div>
  </section>
</template>
