// @vitest-environment happy-dom
import { flushPromises, mount } from '@vue/test-utils';
import { createPinia, setActivePinia } from 'pinia';
import { beforeEach, describe, expect, it, vi } from 'vitest';
import { mountPage } from '#test/mount-page';
import { setClient } from '#test/nuxt-globals';
import DefaultLayout from '~/layouts/default.vue';
import { useAuthStore } from '~/stores/auth';

const support = { orgId: 'B6rTn2YkM8wQz3XpN5vGd', orgSlug: 'acme', orgName: 'Acme Corp', reason: 'Ticket 4822', mode: 'read' };

beforeEach(() => {
  setActivePinia(createPinia());
  setClient('$authClient', { whoami: vi.fn().mockResolvedValue({ source: 'oidc', userId: 'u1', staff: true, support }) });
});

describe('support banner layout', () => {
  it('puts the banner first, in the column flow, above the navbar and the page with its sidebar', async () => {
    await useAuthStore().load();
    const w = mount(DefaultLayout, {
      attachTo: document.body,
      slots: { default: '<div data-testid="page"><aside class="drawer-side">nav</aside></div>' },
      global: { stubs: { AppNavbar: { template: '<header data-testid="navbar" />' }, ToastHost: true, OrgCreateModal: true, ProjectCreateModal: true } },
    });
    await flushPromises();
    const root = w.get('div.flex.min-h-dvh').element;
    const order = [...root.children].map(c => c.getAttribute('data-testid')).filter(Boolean);
    expect(order.slice(0, 3)).toEqual(['support-banner', 'navbar', 'page']);
    const banner = w.get('[data-testid=support-banner]');
    expect(banner.classes()).toEqual(expect.arrayContaining(['sticky', 'top-0']));
    expect(banner.classes()).not.toContain('fixed');
    w.unmount();
  });

  it('publishes the banner height so sticky bars and the sidebar sit below it, and clears it when support ends', async () => {
    await useAuthStore().load();
    const w = await mountPage(DefaultLayout, { attachTo: document.body, global: { stubs: { AppNavbar: true, ToastHost: true, OrgCreateModal: true, ProjectCreateModal: true } } });
    expect(document.documentElement.style.getPropertyValue('--app-banner-h')).toMatch(/px$/);
    useAuthStore().me = { source: 'oidc', userId: 'u1', staff: true } as never;
    await new Promise(r => setTimeout(r, 0));
    expect(document.documentElement.style.getPropertyValue('--app-banner-h')).toBe('');
    w.unmount();
    expect(document.documentElement.style.getPropertyValue('--app-banner-h')).toBe('');
  });
});
