<script setup lang="ts">
import { onClickOutside, onKeyStroke } from '@vueuse/core';
import { useTemplateRef } from 'vue';
import GitHubMark from './GitHubMark.vue';
import GitHubStars from './GitHubStars.vue';
import LocaleSwitch from './LocaleSwitch.vue';
import ThemeToggle from './ThemeToggle.vue';

withDefaults(
  defineProps<{
    appName: string,
    logoSrc: string,
    links: { label: string, href: string }[],
    ctaLabel: string,
    ctaHref: string,
    locales: { code: string, href: string, hreflang: string, name: string, current: boolean }[],
    localeLabel: string,
    themeLabel: string,
    menuLabel: string,
    github: { href: string, label: string, stars: number | null },
    ctaClass?: string,
    widthClass?: string,
  }>(),
  { ctaClass: 'btn btn-accent btn-brutal', widthClass: 'max-w-6xl' },
);

defineSlots<{ logo?: () => unknown }>();

const menu = useTemplateRef<HTMLDetailsElement>('menu');

function closeOnLink(event: MouseEvent) {
  if ((event.target as Element).closest('a') && menu.value) {
    menu.value.open = false;
  }
}

function dismiss() {
  if (!menu.value?.open) {
    return;
  }
  menu.value.open = false;
  menu.value.querySelector('summary')?.focus();
}

onKeyStroke('Escape', dismiss);
onClickOutside(menu, dismiss);
</script>

<template>
  <header class="sticky top-0 z-50 px-4 pt-4 md:px-6">
    <nav
      :class="widthClass"
      class="navbar mx-auto min-h-14 rounded-full border border-base-300 bg-base-100/80 px-3 backdrop-blur md:min-h-15 md:px-4"
    >
      <div class="navbar-start min-w-0 flex-1 gap-2 pe-2">
        <details ref="menu" class="dropdown lg:hidden" @click="closeOnLink">
          <summary class="btn btn-ghost btn-circle btn-sm" :aria-label="menuLabel">
            <svg
              class="size-5"
              viewBox="0 0 24 24"
              fill="none"
              stroke="currentColor"
              stroke-width="2"
              aria-hidden="true"
            >
              <path d="M4 7h16M4 12h16M4 17h16" />
            </svg>
          </summary>
          <ul
            class="menu dropdown-content z-10 mt-3 w-56 rounded-box border border-base-300 bg-base-100 p-2 shadow-card"
          >
            <li v-for="link in links" :key="link.href">
              <a :href="link.href" class="py-3">{{ link.label }}</a>
            </li>
            <li>
              <a :href="github.href" class="py-3"><GitHubMark class="size-5" />{{ github.label }}</a>
            </li>
            <li>
              <div class="flex items-center justify-between gap-3 py-1.5">
                <span aria-hidden="true">{{ localeLabel }}</span>
                <LocaleSwitch :label="localeLabel" :locales="locales" />
              </div>
            </li>
            <li>
              <div class="flex items-center justify-between gap-3 py-1.5">
                <span aria-hidden="true">{{ themeLabel }}</span>
                <ThemeToggle :label="themeLabel" />
              </div>
            </li>
          </ul>
        </details>
        <span
          data-brand
          class="flex min-w-0 items-center gap-2 font-display text-lg font-extrabold"
        >
          <slot name="logo"><img :src="logoSrc" alt="" width="28" height="28" class="size-7 shrink-0"></slot>
          <span data-brand-name class="min-w-0 truncate max-sm:text-base">{{ appName }}</span>
        </span>
      </div>
      <div class="navbar-center hidden lg:flex">
        <ul class="menu menu-horizontal gap-1 px-1">
          <li v-for="link in links" :key="link.href">
            <a
              :href="link.href"
              class="focus-visible:outline-2! focus-visible:outline-solid! focus-visible:outline-offset-2 focus-visible:outline-base-content!"
            >{{ link.label }}</a>
          </li>
        </ul>
      </div>
      <div class="navbar-end w-auto shrink-0 gap-2">
        <div data-cluster class="hidden items-center gap-1 lg:flex">
          <GitHubStars :href="github.href" :label="github.label" :stars="github.stars" />
          <LocaleSwitch :label="localeLabel" :locales="locales" />
          <ThemeToggle :label="themeLabel" />
        </div>
        <a :href="ctaHref" :class="ctaClass" class="max-sm:btn-sm max-sm:px-2">{{ ctaLabel }}</a>
      </div>
    </nav>
  </header>
</template>
