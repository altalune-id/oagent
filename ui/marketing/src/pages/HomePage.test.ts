import { createHead } from '@unhead/vue/client';
import { mount } from '@vue/test-utils';
import { afterAll, describe, expect, it, vi } from 'vite-plus/test';
import { AI_SETUP_OPEN } from '../components/aiSetup';
import { copy } from '../content';
import { site } from '../site';
import HomePage from './HomePage.vue';

const order = ['top', 'setup', 'control', 'channels', 'connect', 'console', 'open-source', 'faq', 'get-started'];

const banRisk = { en: ['unofficial', 'ban'], id: ['tidak resmi', 'memblokir'] };

function pmStrings(locale: 'en' | 'id'): string[] {
  const c = copy[locale];
  return [
    c.nav.cta,
    c.hero.prefix,
    ...c.hero.phrases,
    c.hero.sub,
    c.hero.primaryCta,
    c.hero.secondaryCta,
    ...c.plugIn.steps.flatMap(s => [s.title, s.body]),
    c.knowledge.title,
    c.knowledge.body,
    c.control.title,
    c.control.approvals.title,
    c.control.approvals.body,
    c.control.spend.title,
    c.control.spend.body,
    c.channels.title,
    c.channels.body,
    c.console.title,
    ...c.console.cards.flatMap(card => [card.title, card.body]),
    c.plugIn.title,
    c.openSource.title,
    c.openSource.cloud.title,
    c.openSource.cloud.body,
    c.openSource.selfHost.title,
    c.openSource.selfHost.body,
    ...c.openSource.cloud.points,
    ...c.openSource.selfHost.options.flatMap(x => [x.name, x.detail]),
    c.openSource.selfHost.stack,
    c.footer.copyright,
    c.pricing.body,
    c.pricing.note,
    c.setup.title,
    c.setup.line,
    ...c.faq.items.flatMap(item => [item.q, item.a]),
    c.finalCta.title,
    c.finalCta.cta,
    c.finalCta.github,
    c.plugIn.setup.chat.copy,
    c.plugIn.setup.chat.body,
    c.plugIn.setup.chat.idle,
    c.footer.tagline,
    c.footer.trademarks,
  ];
}

describe.each(['en', 'id'] as const)('HomePage %s', (locale) => {
  const wrapper = mount(HomePage, { props: { locale }, global: { plugins: [createHead()] }, attachTo: document.body });

  afterAll(() => wrapper.unmount());

  it('starts with a skip link to a focusable main', () => {
    const first = wrapper.find('a');
    expect(first.attributes('href')).toBe('#main');
    expect(first.text()).toBe(copy[locale].nav.skipLabel);
    expect(first.classes()).toEqual(expect.arrayContaining(['sr-only', 'focus:not-sr-only', 'focus:min-h-8']));
    const main = wrapper.find('main');
    expect(main.attributes('id')).toBe('main');
    expect(main.attributes('tabindex')).toBe('-1');
  });

  it('orders the sections as planned', () => {
    expect(wrapper.findAll('main > section[id]').map(s => s.attributes('id'))).toEqual(order);
  });

  it('folds Knowledge under Setup and pricing under Open source', () => {
    expect(wrapper.find('#setup #knowledge').exists()).toBe(true);
    expect(wrapper.find('#open-source #pricing').exists()).toBe(true);
  });

  it('puts the ban-risk answer at #faq-5', () => {
    const item = wrapper.find('#faq-5');
    expect(item.find('summary').text()).toBe(copy[locale].channels.risk);
    for (const word of banRisk[locale]) {
      expect(item.text()).toContain(word);
    }
  });

  it('links Setup and the hero secondary CTA to From your AI', () => {
    const c = copy[locale];
    expect(wrapper.find('#setup').findAll('a').find(a => a.text().includes(c.setup.optional))!.attributes('href')).toBe('#connect');
    expect(wrapper.find('#top').findAll('a').find(a => a.text() === c.hero.secondaryCta)!.attributes('href')).toBe('#connect');
  });

  it('keeps the Setup link arrow with its last word', () => {
    const link = wrapper.find('#setup').findAll('a').find(a => a.text().includes(copy[locale].setup.optional))!;
    const tail = link.find('.whitespace-nowrap');
    expect(tail.text()).toBe(`${copy[locale].setup.optional.split(' ').at(-1)} →`);
  });

  it('opens AI setup from the Setup link', async () => {
    const heard = vi.fn();
    window.addEventListener(AI_SETUP_OPEN, heard);
    const event = new MouseEvent('click', { bubbles: true, cancelable: true });
    wrapper.find('#setup').findAll('a').find(a => a.text().includes(copy[locale].setup.optional))!.element.dispatchEvent(event);
    window.removeEventListener(AI_SETUP_OPEN, heard);
    expect(heard).toHaveBeenCalledTimes(1);
    expect(event.defaultPrevented).toBe(true);
  });

  it('leaves room under the footer for the mobile sticky bar', () => {
    const spacer = wrapper.find('[data-sticky-spacer]');
    expect(spacer.exists()).toBe(true);
    expect(spacer.attributes('aria-hidden')).toBe('true');
    expect(spacer.classes()).toContain('sm:hidden');
    expect(wrapper.find('footer').element.compareDocumentPosition(spacer.element) & Node.DOCUMENT_POSITION_FOLLOWING).toBeTruthy();
  });

  it('keeps four stamps on the page', () => {
    expect(wrapper.findAll('.approve-stamp, [data-stamp]')).toHaveLength(4);
  });

  it('links every primary CTA to the login page', () => {
    const primary = wrapper.findAll('a').filter(a => a.text() === copy[locale].hero.primaryCta);
    expect(primary.length).toBe(2);
    for (const a of primary) {
      expect(a.attributes('href')).toBe(site.loginUrl);
    }
  });

  it('shows one copy button, Copy link for the MCP URL, inside step 1', () => {
    expect(wrapper.findAll('button[title]')).toHaveLength(1);
    const button = wrapper.find('#connect button[title]');
    expect(button.text()).toContain(copy[locale].plugIn.setup.chat.copy);
    expect(button.element.closest('[data-step]')).not.toBeNull();
    expect(button.attributes('title')).toBe(site.mcpUrl);
    expect(wrapper.find('#connect code').exists()).toBe(false);
  });

  it('renders every pm string verbatim', () => {
    const text = wrapper.text().replace(/\s+/g, ' ');
    for (const s of pmStrings(locale)) {
      expect(text).toContain(s);
    }
  });

  it('keeps the copy bar out of the hero and the final CTA', () => {
    expect(wrapper.find('#top code').exists()).toBe(false);
    expect(wrapper.find('#get-started code').exists()).toBe(false);
  });

  it('links the cloud to login and self-hosting to GitHub', () => {
    const section = wrapper.find('#open-source');
    expect(section.find(`a[href="${site.loginUrl}"]`).exists()).toBe(true);
    expect(section.find(`a[href="${site.githubUrl}"]`).exists()).toBe(true);
  });

  it('links the GitHub repo from the FAQ and the final CTA', () => {
    expect(wrapper.find('#faq').find(`a[href="${site.githubUrl}"]`).exists()).toBe(true);
    const github = wrapper.find('#get-started').findAll('a').find(a => a.text() === copy[locale].finalCta.github)!;
    expect(github.attributes('href')).toBe(site.githubUrl);
  });

  it('dresses the nav CTA like the hero primary button', () => {
    const nav = wrapper.find('nav').findAll('a').find(a => a.attributes('href') === site.loginUrl)!;
    expect(nav.classes()).toEqual(expect.arrayContaining(['btn', 'btn-primary', 'btn-shove']));
  });

  it('puts the trademark line in the footer note', () => {
    expect(wrapper.find('footer [data-note]').text()).toBe(copy[locale].footer.trademarks);
  });

  it('links the footer apps to site.apps', () => {
    const hrefs = wrapper.find('footer').findAll('a').map(a => a.attributes('href'));
    for (const app of site.apps) {
      expect(hrefs).toContain(app.href);
    }
  });
});
