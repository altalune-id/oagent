// @vitest-environment happy-dom
import { create } from '@bufbuild/protobuf';
import { timestampFromDate } from '@bufbuild/protobuf/wkt';
import { flushPromises } from '@vue/test-utils';
import { createPinia, setActivePinia } from 'pinia';
import { beforeEach, describe, expect, it, vi } from 'vitest';
import { AdminUserSchema } from '#gen/admin/v1/admin_pb';
import { mountPage } from '#test/mount-page';
import { connectError, setClient, setKnownKeys, setRoute } from '#test/nuxt-globals';
import Users from '~/pages/admin/users.vue';

const at = new Date('2026-12-01T10:00:00Z');
const ann = create(AdminUserSchema, { id: 'An6rTn2YkM8wQz3XpN5vG', email: 'ann@example.com', name: 'Ann', orgCount: 2n, lastSignInAt: timestampFromDate(at) });
const boss = create(AdminUserSchema, { id: 'Bs6rTn2YkM8wQz3XpN5vG', email: 'admin@example.com', name: 'Admin', orgCount: 1n, staff: true });

function admin(over: Record<string, ReturnType<typeof vi.fn>> = {}) {
  const c = {
    listUsers: vi.fn().mockResolvedValue({ users: [ann, boss] }),
    suspendUser: vi.fn().mockResolvedValue({ user: create(AdminUserSchema, { ...ann, suspendedAt: timestampFromDate(at) }) }),
    unsuspendUser: vi.fn().mockResolvedValue({ user: ann }),
    ...over,
  };
  setClient('$adminClient', c);
  return c;
}

const row = (w: Awaited<ReturnType<typeof mountPage>>, email: string) => w.findAll('tbody tr').find(r => r.text().includes(email))!;

beforeEach(() => {
  setActivePinia(createPinia());
  setRoute({ path: '/admin/users' });
});

describe('admin users', () => {
  it('lists email, orgs, last sign-in and status; staff rows have no Suspend', async () => {
    admin();
    const w = await mountPage(Users);
    expect(w.get('h1').text()).toBe('admin.users_title');
    expect(row(w, 'ann@example.com').text()).toContain('2026');
    expect(row(w, 'ann@example.com').text()).toContain('admin.suspend');
    expect(row(w, 'admin@example.com').text()).toContain('admin.staff');
    expect(row(w, 'admin@example.com').text()).not.toContain('admin.suspend');
  });

  it('asks before suspending, then shows the row suspended and offers Unsuspend', async () => {
    const c = admin();
    const w = await mountPage(Users, { attachTo: document.body });
    await row(w, 'ann@example.com').findAll('button').find(b => b.text() === 'admin.suspend')!.trigger('click');
    expect(c.suspendUser).not.toHaveBeenCalled();
    expect(w.text()).toContain('admin.suspend_title');
    await w.findAll('dialog button').find(b => b.text() === 'admin.suspend')!.trigger('click');
    await flushPromises();
    expect(c.suspendUser).toHaveBeenCalledWith({ userId: 'An6rTn2YkM8wQz3XpN5vG', reason: '' });
    expect(row(w, 'ann@example.com').text()).toContain('admin.suspended');

    await row(w, 'ann@example.com').findAll('button').find(b => b.text() === 'admin.unsuspend')!.trigger('click');
    await w.findAll('dialog button').find(b => b.text() === 'admin.unsuspend')!.trigger('click');
    await flushPromises();
    expect(c.unsuspendUser).toHaveBeenCalledWith({ userId: 'An6rTn2YkM8wQz3XpN5vG' });
    w.unmount();
  });

  it('suspends once on a double click, with the optional reason', async () => {
    const c = admin();
    const w = await mountPage(Users, { attachTo: document.body });
    await row(w, 'ann@example.com').findAll('button').find(b => b.text() === 'admin.suspend')!.trigger('click');
    await w.get('dialog textarea').setValue('spam reports');
    const confirm = w.findAll('dialog button').find(b => b.text() === 'admin.suspend')!;
    await Promise.all([confirm.trigger('click'), confirm.trigger('click')]);
    await flushPromises();
    expect(c.suspendUser).toHaveBeenCalledTimes(1);
    expect(c.suspendUser).toHaveBeenCalledWith({ userId: 'An6rTn2YkM8wQz3XpN5vG', reason: 'spam reports' });
    w.unmount();
  });

  it('marks staff and suspended rows with the badge classes and a fixed-width status', async () => {
    admin({ listUsers: vi.fn().mockResolvedValue({ users: [create(AdminUserSchema, { ...ann, suspendedAt: timestampFromDate(at) }), boss] }) });
    const w = await mountPage(Users);
    expect(row(w, 'admin@example.com').get('.badge').classes()).toEqual(['badge', 'badge-sm', 'badge-ghost']);
    expect(row(w, 'ann@example.com').get('.badge').classes()).toEqual(['badge', 'badge-sm', 'badge-error', 'badge-soft', 'text-base-content']);
    expect(w.get('table').classes()).toContain('table-fixed');
    const heads = w.findAll('th').map(th => [th.text(), th.classes()] as const);
    expect(heads.find(([text]) => text === 'admin.col_status')![1]).toContain('w-32');
    expect(heads.find(([text]) => text === 'admin.col_actions')![1]).toContain('w-28');
  });

  it('marks an active row with a success badge and confirms Unsuspend in primary, not error', async () => {
    admin({ listUsers: vi.fn().mockResolvedValue({ users: [create(AdminUserSchema, { ...ann, suspendedAt: timestampFromDate(at) }), create(AdminUserSchema, { ...ann, id: 'Bb6rTn2YkM8wQz3XpN5vG', email: 'bo@example.com' })] }) });
    const w = await mountPage(Users, { attachTo: document.body });
    expect(row(w, 'bo@example.com').get('.badge').classes()).toEqual(['badge', 'badge-sm', 'badge-success', 'badge-soft', 'text-base-content']);
    await row(w, 'ann@example.com').findAll('button').find(b => b.text() === 'admin.unsuspend')!.trigger('click');
    const confirm = w.findAll('dialog button').find(b => b.text() === 'admin.unsuspend')!;
    expect(confirm.classes()).toContain('btn-primary');
    expect(confirm.classes()).not.toContain('btn-error');
    w.unmount();
  });

  it('shows USR005 inline in the confirm', async () => {
    setKnownKeys('apperror.USR005');
    admin({ suspendUser: vi.fn().mockRejectedValue(connectError('USR005')) });
    const w = await mountPage(Users, { attachTo: document.body });
    await row(w, 'ann@example.com').findAll('button').find(b => b.text() === 'admin.suspend')!.trigger('click');
    await w.findAll('dialog button').find(b => b.text() === 'admin.suspend')!.trigger('click');
    await flushPromises();
    expect(w.get('dialog').text()).toContain('apperror.USR005');
    w.unmount();
  });
});
