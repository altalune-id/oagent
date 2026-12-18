// @vitest-environment happy-dom
import { create } from '@bufbuild/protobuf';
import { timestampFromDate } from '@bufbuild/protobuf/wkt';
import { flushPromises, RouterLinkStub } from '@vue/test-utils';
import { createPinia, setActivePinia } from 'pinia';
import { beforeEach, describe, expect, it, vi } from 'vitest';
import { AdminOrgSchema, AdminProjectSchema } from '#gen/admin/v1/admin_pb';
import { mountPage } from '#test/mount-page';
import { navigateTo, setClient, setRoute } from '#test/nuxt-globals';
import OrgDetail from '~/pages/admin/orgs/[org].vue';
import Orgs from '~/pages/admin/orgs/index.vue';

const orgId = 'B6rTn2YkM8wQz3XpN5vGd';
const at = new Date('2026-12-01T10:00:00Z');
const acme = create(AdminOrgSchema, { id: orgId, slug: 'acme', name: 'Acme', plan: 'first', memberCount: 3n, projectCount: 2n, lastActiveAt: timestampFromDate(at), createdAt: timestampFromDate(at) });
const support = { orgId, orgSlug: 'acme', orgName: 'Acme', reason: 'ticket 42', mode: 'read' };

function admin(over: Record<string, ReturnType<typeof vi.fn>> = {}) {
  const c = {
    listOrgs: vi.fn().mockResolvedValue({ orgs: [acme] }),
    getOrg: vi.fn().mockResolvedValue({ org: acme, ownerEmails: ['owner@example.com'], projects: [create(AdminProjectSchema, { id: 'Pr6rTn2YkM8wQz3XpN5vG', slug: 'support', name: 'Support Copilot', createdAt: timestampFromDate(at) })] }),
    startSupport: vi.fn().mockResolvedValue({ support }),
    ...over,
  };
  setClient('$adminClient', c);
  return c;
}

beforeEach(() => {
  setClient('$authClient', { whoami: vi.fn().mockResolvedValueOnce({ source: 'oidc', userId: 'u1', staff: true }).mockResolvedValue({ source: 'oidc', userId: 'u1', staff: true, support, activeOrgSlug: 'acme' }) });
  setClient('$orgClient', { listOrgs: vi.fn().mockResolvedValue({ orgs: [] }) });
  setActivePinia(createPinia());
});

describe('admin organizations', () => {
  it('lists name, public id, plan, members, projects and last active', async () => {
    admin();
    setRoute({ path: '/admin/orgs' });
    const w = await mountPage(Orgs);
    await flushPromises();
    expect(w.get('h1').text()).toBe('admin.orgs_title');
    const text = w.text();
    for (const part of ['Acme', orgId, 'first', '3', '2', '2026']) {
      expect(text).toContain(part);
    }
    expect(w.findAllComponents(RouterLinkStub).some(l => l.props('to') === '/admin/orgs/acme')).toBe(true);
  });

  it('shows the load error with a retry', async () => {
    admin({ listOrgs: vi.fn().mockRejectedValue(new Error('down')) });
    const w = await mountPage(Orgs);
    expect(w.text()).toContain('error.load_orgs');
    expect(w.text()).toContain('common.retry');
  });
});

describe('admin organization detail', () => {
  it('lists projects and assumes the org with a reason', async () => {
    const c = admin();
    setRoute({ path: '/admin/orgs/acme', params: { org: 'acme' } });
    const w = await mountPage(OrgDetail, { attachTo: document.body });
    await flushPromises();
    expect(c.getOrg).toHaveBeenCalledWith({ orgId });
    expect(w.text()).toContain('Support Copilot');
    expect(w.text()).toContain('Pr6rTn2YkM8wQz3XpN5vG');
    expect(w.text()).toContain('admin.owners');
    expect(w.text()).toContain('owner@example.com');
    expect(w.findAll('.rounded-box .rounded-box table')).toHaveLength(0);

    await w.findAll('button').find(b => b.text().includes('support.assume'))!.trigger('click');
    expect(w.text()).toContain('support.assume_title|{"org":"Acme"}');
    expect(w.text()).toContain('support.assume_body');
    await w.get('textarea').setValue('ticket 42');
    await w.findAll('button').find(b => b.text() === 'support.enter')!.trigger('click');
    await flushPromises();
    expect(c.startSupport).toHaveBeenCalledWith({ orgId, reason: 'ticket 42' });
    expect(navigateTo).toHaveBeenCalledWith('/o/acme');
    w.unmount();
  });

  it('shows the list load error, not "not found", when the organizations failed to load', async () => {
    admin({ listOrgs: vi.fn().mockRejectedValue(new Error('down')) });
    setRoute({ path: '/admin/orgs/acme', params: { org: 'acme' } });
    const w = await mountPage(OrgDetail);
    expect(w.text()).toContain('error.load_orgs');
    expect(w.text()).not.toContain('admin.org_not_found');
  });

  it('shows an empty state for an unknown slug', async () => {
    const c = admin();
    setRoute({ path: '/admin/orgs/nope', params: { org: 'nope' } });
    const w = await mountPage(OrgDetail);
    expect(w.text()).toContain('admin.org_not_found');
    expect(c.getOrg).not.toHaveBeenCalled();
  });
});
