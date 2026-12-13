<script setup lang="ts">
import type { Locale } from '../site';
import { useHead } from '@unhead/vue';
import { computed } from 'vue';
import StickyCta from '../components/StickyCta.vue';
import { copy as allCopy } from '../content';
import ChannelsSection from '../sections/ChannelsSection.vue';
import ConsoleSection from '../sections/ConsoleSection.vue';
import ControlSection from '../sections/ControlSection.vue';
import FaqSection from '../sections/FaqSection.vue';
import FinalCtaSection from '../sections/FinalCtaSection.vue';
import HeroSection from '../sections/HeroSection.vue';
import OpenSourceSection from '../sections/OpenSourceSection.vue';
import PlugInSection from '../sections/PlugInSection.vue';
import SetupSection from '../sections/SetupSection.vue';
import { pageHead } from '../seo';
import SiteFooter from '../shared/components/SiteFooter.vue';
import SiteNav from '../shared/components/SiteNav.vue';
import { site } from '../site';

const props = defineProps<{ locale: Locale }>();

const c = computed(() => allCopy[props.locale]);
const other = computed(() => site.pages.find(page => page.locale !== props.locale)!);
const localeHref = computed(() => site.base + other.value.path.slice(1));
const localeNames = { en: 'English', id: 'Bahasa Indonesia' } as const;
const locales = computed(() =>
  site.pages.map(page => ({
    code: page.locale.toUpperCase(),
    href: site.base + page.path.slice(1),
    hreflang: page.hreflang,
    name: localeNames[page.locale],
    current: page.locale === props.locale,
  })),
);
const github = computed(() => ({ href: site.githubUrl, label: c.value.nav.githubLabel, stars: __GITHUB_STARS__ }));
const mark = `${import.meta.env.BASE_URL}oagent-mark.svg`;

const head = pageHead(props.locale, __SITE_NOINDEX__);
useHead({ ...head, meta: head.meta.map(m => ({ ...m })), link: head.link.map(l => ({ ...l })) });
</script>

<template>
  <a
    href="#main"
    class="btn btn-sm sr-only z-[60] focus:not-sr-only focus:fixed focus:top-4 focus:left-4 focus:min-h-8 focus:px-4"
  >{{ c.nav.skipLabel }}</a>
  <SiteNav
    app-name="OAgent"
    :logo-src="mark"
    :links="c.nav.links"
    :cta-label="c.nav.cta"
    :cta-href="site.loginUrl"
    :locales="locales"
    :locale-label="c.nav.languageLabel"
    :theme-label="c.nav.themeLabel"
    :menu-label="c.nav.menuLabel"
    :github="github"
    cta-class="btn btn-primary btn-shove"
  />
  <main id="main" tabindex="-1" class="outline-none">
    <HeroSection :copy="c.hero" :mocks="c.mocks.hero" :pause-label="c.nav.pauseLabel" :play-label="c.nav.playLabel" />
    <SetupSection :copy="c.setup" :knowledge="c.knowledge" :knowledge-mock="c.mocks.knowledge" :pause-label="c.nav.pauseLabel" :play-label="c.nav.playLabel" />
    <ControlSection :copy="c.control" :mocks="c.mocks" :pause-label="c.nav.pauseLabel" :play-label="c.nav.playLabel" />
    <ChannelsSection :copy="c.channels" :mocks="c.mocks.channels" :hero="c.mocks.hero" />
    <PlugInSection :copy="c.plugIn" :copy-bar="c.copyBar" :mocks="c.mocks.steps" :pause-label="c.nav.pauseLabel" :play-label="c.nav.playLabel" />
    <ConsoleSection :copy="c.console" :mocks="c.mocks.console" />
    <OpenSourceSection :copy="c.openSource" :pricing="c.pricing" />
    <FaqSection :copy="c.faq" />
    <FinalCtaSection :copy="c.finalCta" />
  </main>
  <SiteFooter
    :apps="[...site.apps]"
    :legal="[
      { label: c.footer.terms, href: site.termsUrl },
      { label: c.footer.privacy, href: site.privacyUrl },
    ]"
    :resources="[{ label: c.footer.github, href: site.githubUrl }]"
    :tagline="c.footer.tagline"
    :copyright="c.footer.copyright"
    :locale-href="localeHref"
    :locale-label="c.nav.localeLabel"
    :column-titles="c.footer.columnTitles"
    :note="c.footer.trademarks"
  >
    <template #brand>
      <p class="mb-2 flex items-center gap-2 font-display text-lg font-bold">
        <img :src="mark" alt="" width="28" height="28" class="size-7">OAgent
      </p>
    </template>
  </SiteFooter>
  <StickyCta :label="c.hero.primaryCta" :href="site.loginUrl" after="top" />
  <div data-sticky-spacer aria-hidden="true" class="h-[calc(4.5rem+env(safe-area-inset-bottom))] sm:hidden" />
</template>
