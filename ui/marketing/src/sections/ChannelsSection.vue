<script setup lang="ts">
import type { SiteCopy } from '../content';
import { jumpTo } from '../components/jump';
import { apiJson } from '../mocks/apiJson';
import MockUrlBar from '../mocks/MockUrlBar.vue';
import { appHost } from '../site';
import SectionEyebrow from './SectionEyebrow.vue';

defineProps<{ copy: SiteCopy['channels'], mocks: SiteCopy['mocks']['channels'], hero: SiteCopy['mocks']['hero'] }>();

function openFaq(event: MouseEvent) {
  const item = document.getElementById('faq-5');
  if (item instanceof HTMLDetailsElement) {
    item.open = true;
    jumpTo(event, 'faq-5');
    item.querySelector('summary')?.focus({ preventScroll: true });
  }
}
</script>

<template>
  <section id="channels" class="section-y">
    <div class="mx-auto max-w-6xl px-4 md:px-6">
      <div class="grid grid-cols-1 gap-x-[clamp(20px,4vw,56px)] gap-y-5 lg:grid-cols-2 lg:items-end">
        <div class="flex flex-col items-start gap-4">
          <SectionEyebrow :text="copy.eyebrow" />
          <h2 class="font-display text-display-2 font-bold text-balance">
            {{ copy.title }}
          </h2>
        </div>
        <div class="flex max-w-[540px] flex-col items-start gap-3">
          <p class="text-lead opacity-80">
            {{ copy.body }}
          </p>
          <a class="link font-semibold" href="#faq-5" @click="openFaq">{{ copy.risk }} <span aria-hidden="true">→</span></a>
        </div>
      </div>
      <div role="img" :aria-label="mocks.alt" class="mt-[clamp(32px,4vw,48px)]">
        <div aria-hidden="true" class="flex flex-col items-center gap-4">
          <span class="brutal grid size-16 place-items-center bg-primary text-primary-content">
            <svg viewBox="0 0 24 24" class="size-8" fill="none" stroke="currentColor" stroke-width="2"><rect x="4" y="7" width="16" height="12" rx="3" /><path d="M12 3v4M9 12h.01M15 12h.01M9 16h6" /></svg>
          </span>
          <div class="grid w-full grid-cols-1 gap-4 sm:grid-cols-2">
            <div class="h-8 border-r-2 border-dashed border-[var(--brutal-line)] max-sm:hidden" />
            <div class="h-8 border-l-2 border-dashed border-[var(--brutal-line)] max-sm:hidden" />
            <div class="card brutal bg-base-100 p-4">
              <p class="mb-3 flex items-center gap-2 text-sm font-semibold">
                <svg viewBox="0 0 24 24" class="size-4" fill="none" stroke="currentColor" stroke-width="2" stroke-linejoin="round"><path d="M4 20l1.3-3.9A8 8 0 1 1 8 18.7L4 20z" /></svg>
                WhatsApp
              </p>
              <div class="flex flex-col gap-1 rounded-field bg-neutral p-3 text-sm text-neutral-content">
                <div class="chat chat-start">
                  <div class="chat-bubble">
                    {{ hero.ask }}
                  </div>
                </div>
                <div class="flex flex-wrap gap-2 ps-2">
                  <span class="badge badge-sm gap-1">
                    <svg viewBox="0 0 24 24" class="size-3" fill="none" stroke="currentColor" stroke-width="2"><rect x="9" y="3" width="6" height="11" rx="3" /><path d="M5 11a7 7 0 0 0 14 0M12 18v3" /></svg>
                    {{ mocks.voiceNote }}
                  </span>
                  <span class="badge badge-sm gap-1">
                    <svg viewBox="0 0 24 24" class="size-3" fill="none" stroke="currentColor" stroke-width="2"><rect x="3" y="5" width="18" height="14" rx="2" /><circle cx="9" cy="11" r="2" /><path d="M21 17l-6-5-9 7" /></svg>
                    {{ mocks.photo }}
                  </span>
                </div>
                <div class="chat chat-end">
                  <div class="chat-bubble chat-bubble-primary">
                    {{ hero.answer }}
                  </div>
                </div>
              </div>
            </div>
            <div class="card brutal bg-base-100 p-4">
              <div class="flex h-full flex-col overflow-hidden rounded-field border-2 border-[var(--brutal-line)]">
                <MockUrlBar :host="appHost" :path="hero.apiPath.replace(/^\w+ /, '')" :badge="mocks.api" />
                <div class="flex flex-1 flex-col gap-2 p-3 font-mono text-xs leading-snug">
                  <pre class="rounded-field bg-base-200 px-2 py-1.5 whitespace-pre-wrap [overflow-wrap:anywhere]" v-text="apiJson('message', hero.ask)" />
                  <pre class="rounded-field bg-primary px-2 py-1.5 whitespace-pre-wrap text-primary-content [overflow-wrap:anywhere]" v-text="apiJson('reply', hero.answer)" />
                </div>
              </div>
            </div>
          </div>
        </div>
      </div>
    </div>
  </section>
</template>
