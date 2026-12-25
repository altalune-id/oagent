<script setup lang="ts">
import type { SiteCopy } from '../content';
import { computed } from 'vue';
import { jumpTo } from '../components/jump';
import MockUrlBar from '../mocks/MockUrlBar.vue';
import { appHost } from '../site';
import SectionEyebrow from './SectionEyebrow.vue';

const props = defineProps<{ copy: SiteCopy['channels'], mocks: SiteCopy['mocks']['channels'], hero: SiteCopy['mocks']['hero'] }>();

const settings = computed(() => [
  `baseURL: "https://${appHost}/api/v1/openai"`,
  `apiKey: "${props.mocks.key}"`,
  `model: "${props.mocks.agentId}"`,
].join('\n'));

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
        <div aria-hidden="true" class="flex flex-col items-center">
          <span class="brutal grid size-16 place-items-center bg-primary text-primary-content">
            <svg viewBox="0 0 24 24" class="size-8" fill="none" stroke="currentColor" stroke-width="2"><rect x="4" y="7" width="16" height="12" rx="3" /><path d="M12 3v4M9 12h.01M15 12h.01M9 16h6" /></svg>
          </span>
          <div class="w-full max-lg:hidden">
            <div class="mx-auto h-6 w-0 border-l-2 border-dashed border-[var(--brutal-line)]" />
            <div class="relative h-6">
              <div class="absolute inset-y-0 inset-x-[calc((100%-2rem)/6)] border-2 border-b-0 border-dashed border-[var(--brutal-line)]" />
              <div class="absolute inset-y-0 left-1/2 -translate-x-1/2 border-l-2 border-dashed border-[var(--brutal-line)]" />
            </div>
          </div>
          <div class="mx-auto grid w-full max-w-xl grid-cols-1 gap-4 max-lg:mt-4 lg:max-w-none lg:grid-cols-3">
            <div class="card brutal bg-base-100 p-4">
              <p class="mb-3 flex flex-wrap items-center gap-2 text-sm font-semibold">
                <svg viewBox="0 0 24 24" class="size-4 shrink-0" fill="none" stroke="currentColor" stroke-width="2" stroke-linejoin="round"><path d="M4 20l1.3-3.9A8 8 0 1 1 8 18.7L4 20z" /></svg>
                WhatsApp
              </p>
              <div class="flex flex-1 flex-col justify-center gap-1 rounded-field bg-neutral p-3 text-sm text-neutral-content">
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
              <p class="mb-3 flex flex-wrap items-center gap-2 text-sm font-semibold">
                <svg viewBox="0 0 24 24" class="size-4 shrink-0" fill="none" stroke="currentColor" stroke-width="2" stroke-linejoin="round"><circle cx="12" cy="12" r="9" /><path d="M3 12h18M12 3a14 14 0 0 1 0 18M12 3a14 14 0 0 0 0 18" /></svg>
                {{ mocks.site }}
              </p>
              <div class="flex flex-1 flex-col overflow-hidden rounded-field border-2 border-[var(--brutal-line)]">
                <MockUrlBar :host="hero.agent.knowledge" path="" />
                <div class="flex flex-1 items-end gap-3 bg-base-200 p-3">
                  <div class="flex w-14 shrink-0 flex-col gap-2 self-stretch">
                    <div class="h-2 rounded-field bg-base-300" />
                    <div class="flex-1 rounded-field bg-base-300" />
                    <div class="flex-1 rounded-field bg-base-300" />
                  </div>
                  <div class="min-w-0 flex-1 overflow-hidden rounded-box border-2 border-[var(--brutal-line)] bg-base-100 text-sm">
                    <div class="flex items-center gap-2 border-b-2 border-[var(--brutal-line)] px-3 py-2 text-xs font-semibold">
                      <span class="grid size-5 place-items-center rounded-full bg-primary text-primary-content">
                        <svg viewBox="0 0 24 24" class="size-3" fill="none" stroke="currentColor" stroke-width="2" stroke-linejoin="round"><path d="M4 20l1.3-3.9A8 8 0 1 1 8 18.7L4 20z" /></svg>
                      </span>
                      {{ hero.agent.name }}
                    </div>
                    <div class="p-2">
                      <div class="chat chat-end">
                        <div class="chat-bubble">
                          {{ hero.ask }}
                        </div>
                      </div>
                      <div class="chat chat-start">
                        <div class="chat-bubble chat-bubble-primary">
                          {{ hero.answer }}
                        </div>
                      </div>
                    </div>
                  </div>
                </div>
              </div>
            </div>
            <div class="card brutal bg-base-100 p-4">
              <p class="mb-3 flex flex-wrap items-center gap-2 text-sm font-semibold">
                <svg viewBox="0 0 24 24" class="size-4 shrink-0" fill="none" stroke="currentColor" stroke-width="2" stroke-linejoin="round"><path d="M8 8l-4 4 4 4M16 8l4 4-4 4" /></svg>
                {{ mocks.app }}
                <span class="badge badge-sm ms-auto whitespace-nowrap border-[var(--brutal-line)]">{{ mocks.sdk }}</span>
              </p>
              <div class="flex flex-1 flex-col justify-center gap-2 rounded-field border-2 border-[var(--brutal-line)] p-3 font-mono text-[11px] leading-snug">
                <pre class="rounded-field bg-base-200 px-1.5 py-1.5 whitespace-pre-wrap [overflow-wrap:anywhere]" v-text="settings" />
                <pre class="rounded-field bg-base-200 px-1.5 py-1.5 whitespace-pre-wrap [overflow-wrap:anywhere]" v-text="hero.ask" />
                <pre class="rounded-field bg-primary px-1.5 py-1.5 whitespace-pre-wrap text-primary-content [overflow-wrap:anywhere]" v-text="hero.answer" />
              </div>
            </div>
          </div>
        </div>
      </div>
    </div>
  </section>
</template>
