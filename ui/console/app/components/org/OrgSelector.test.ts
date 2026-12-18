// @vitest-environment happy-dom
import { flushPromises, mount } from '@vue/test-utils';
import { createPinia, setActivePinia } from 'pinia';
import { beforeEach, describe, expect, it, vi } from 'vitest';
import { fakeStorage, navigateTo, setClient, setRoute } from '#test/nuxt-globals';
import { useAuthStore } from '~/stores/auth';
import { useOrgsStore } from '~/stores/orgs';
import OrgSelector from './OrgSelector.vue';

const rows = (w: ReturnType<typeof mount>) => w.findAll('ul.menu li > button').map(b => b.text());
const support = { orgId: 'B6rTn2YkM8wQz3XpN5vGd', orgSlug: 'acme', orgName: 'Acme', reason: 'ticket 42', mode: 'read' };

beforeEach(() => {
  setActivePinia(createPinia());
  vi.stubGlobal('localStorage', fakeStorage());
  useOrgsStore().items = [{ id: 'B6rTn2YkM8wQz3XpN5vGd', slug: 'acme', name: 'Acme' }, { id: 'Sy6rTn2YkM8wQz3XpN5vG', slug: 'system', name: 'System' }];
  useOrgsStore().loaded = true;
});

describe('orgSelector platform entry', () => {
  it('is shown only to staff and opens the admin organizations', async () => {
    setRoute({ path: '/o/acme', params: { org: 'acme' } });
    useAuthStore().me = { source: 'oidc', userId: 'u1', staff: false } as never;
    expect(rows(mount(OrgSelector))).not.toContain('admin.platform');

    useAuthStore().me = { source: 'oidc', userId: 'u1', staff: true } as never;
    const w = mount(OrgSelector);
    const entry = w.findAll('ul.menu li > button').find(b => b.text() === 'admin.platform')!;
    await entry.trigger('click');
    expect(navigateTo).toHaveBeenCalledWith('/admin/orgs');
  });

  it('names the platform in the trigger on admin pages', () => {
    setRoute({ path: '/admin/orgs' });
    useAuthStore().me = { source: 'oidc', userId: 'u1', staff: true } as never;
    expect(mount(OrgSelector).get('button[popovertarget]').text()).toContain('admin.platform');
  });

  it('ends a support session before switching to another org', async () => {
    setRoute({ path: '/o/acme', params: { org: 'acme' } });
    const calls: string[] = [];
    setClient('$authClient', {
      whoami: vi.fn().mockResolvedValueOnce({ source: 'oidc', userId: 'u1', staff: true, support, activeOrgSlug: 'acme' }).mockResolvedValue({ source: 'oidc', userId: 'u1', staff: true, activeOrgSlug: 'acme' }),
      setActiveOrg: vi.fn(async () => {
        calls.push('setActiveOrg');
        return { me: { source: 'oidc', userId: 'u1', staff: true, activeOrgSlug: 'system' } };
      }),
    });
    setClient('$adminClient', { exitSupport: vi.fn(async () => {
      calls.push('exitSupport');
      return {};
    }) });
    setClient('$orgClient', { listOrgs: vi.fn().mockResolvedValue({ orgs: [{ id: 'Sy6rTn2YkM8wQz3XpN5vG', slug: 'system', name: 'System' }] }) });
    setClient('$projectClient', { listProjects: vi.fn().mockResolvedValue({ projects: [] }) });
    setActivePinia(createPinia());
    useOrgsStore().items = [{ id: 'B6rTn2YkM8wQz3XpN5vGd', slug: 'acme', name: 'Acme' }, { id: 'Sy6rTn2YkM8wQz3XpN5vG', slug: 'system', name: 'System' }];
    useOrgsStore().loaded = true;
    const w = mount(OrgSelector);
    await w.findAll('ul.menu li > button').find(b => b.text() === 'System')!.trigger('click');
    await flushPromises();
    expect(calls).toEqual(['exitSupport', 'setActiveOrg']);
    expect(navigateTo).toHaveBeenLastCalledWith('/o/system');
  });
});
