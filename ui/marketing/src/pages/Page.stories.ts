import type { Meta, StoryObj } from '@storybook/vue3-vite';
import { copy } from '../content';
import ChannelsSection from '../sections/ChannelsSection.vue';
import ConsoleSection from '../sections/ConsoleSection.vue';
import ControlSection from '../sections/ControlSection.vue';
import FaqSection from '../sections/FaqSection.vue';
import FinalCtaSection from '../sections/FinalCtaSection.vue';
import HeroSection from '../sections/HeroSection.vue';
import OpenSourceSection from '../sections/OpenSourceSection.vue';
import PlugInSection from '../sections/PlugInSection.vue';
import SetupSection from '../sections/SetupSection.vue';
import SiteFooter from '../shared/components/SiteFooter.vue';
import { site } from '../site';
import HomePage from './HomePage.vue';

const c = copy.en;
const components = {
  ChannelsSection,
  ConsoleSection,
  ControlSection,
  FaqSection,
  FinalCtaSection,
  HeroSection,
  PlugInSection,
  SetupSection,
  OpenSourceSection,
  SiteFooter,
  HomePage,
};

function story(template: string): StoryObj {
  return { render: () => ({ components, setup: () => ({ c, site }), template }) };
}

const meta: Meta = { title: 'Page', parameters: { layout: 'fullscreen' } };
export default meta;

export const Hero = story(`<div class="pt-20"><HeroSection :copy="c.hero" :mocks="c.mocks.hero" :pause-label="c.nav.pauseLabel" :play-label="c.nav.playLabel" /></div>`);
export const Steps = story(`<PlugInSection :copy="c.plugIn" :copy-bar="c.copyBar" :mocks="c.mocks.steps" :pause-label="c.nav.pauseLabel" :play-label="c.nav.playLabel" />`);
export const Control = story(`<ControlSection :copy="c.control" :mocks="c.mocks" :pause-label="c.nav.pauseLabel" :play-label="c.nav.playLabel" />`);
export const Channels = story(`<ChannelsSection :copy="c.channels" :mocks="c.mocks.channels" :hero="c.mocks.hero" />`);
export const Console = story(`<ConsoleSection :copy="c.console" :mocks="c.mocks.console" />`);
export const OpenSource = story(`<OpenSourceSection :copy="c.openSource" :pricing="c.pricing" />`);
export const Setup = story(`<SetupSection :copy="c.setup" :knowledge="c.knowledge" :knowledge-mock="c.mocks.knowledge" :pause-label="c.nav.pauseLabel" :play-label="c.nav.playLabel" />`);
export const Faq = story(`<FaqSection :copy="c.faq" />`);
export const FinalCta = story(`<FinalCtaSection :copy="c.finalCta" />`);
export const Footer = story(`
  <SiteFooter
    :apps="[...site.apps]"
    :legal="[{ label: c.footer.terms, href: site.termsUrl }, { label: c.footer.privacy, href: site.privacyUrl }]"
    :resources="[{ label: c.footer.github, href: site.githubUrl }]"
    :tagline="c.footer.tagline"
    :copyright="c.footer.copyright"
    locale-href="#"
    :locale-label="c.nav.localeLabel"
    :column-titles="c.footer.columnTitles"
  />`);
export const Full = story(`<HomePage locale="en" />`);
export const FullId = story(`<HomePage locale="id" />`);
