// @vitest-environment happy-dom
import { create } from '@bufbuild/protobuf';
import { flushPromises, mount } from '@vue/test-utils';
import { createPinia, setActivePinia } from 'pinia';
import { beforeEach, describe, expect, it, vi } from 'vitest';
import { defineComponent, h } from 'vue';

import { WhoamiResponseSchema } from '#gen/auth/v1/auth_pb';
import { RoleSchema } from '#gen/role/v1/role_pb';
import { mountPage } from '#test/mount-page';
import { connectError, setClient, setKnownKeys, setRoute } from '#test/nuxt-globals';
import { useOrgNav } from '~/components/layout/useOrgNav';
import InviteModal from '~/components/member/invite/InviteModal.vue';
import PendingInvites from '~/components/member/invite/PendingInvites.vue';
import MemberList from '~/components/member/MemberList.vue';
import Roles from '~/pages/o/[org]/settings/roles.vue';
import { useAuthStore } from '~/stores/auth';
import { useOrgsStore } from '~/stores/orgs';

const orgId = 'B6rTn2YkM8wQz3XpL5vGd';
const viewer = create(RoleSchema, { id: 'R3StGXR8Z5jdHj6BmyT2a', name: 'Viewer', description: 'Reads agents', permissions: ['agent:read'], memberCount: 2n });

function whoami(permissions: string[]) {
  setClient('$authClient', { whoami: vi.fn().mockResolvedValue(create(WhoamiResponseSchema, { userId: 'FtGrdYskgDVDf8apKsMdn', permissions })) });
}

let client: Record<string, ReturnType<typeof vi.fn>>;

beforeEach(() => {
  setActivePinia(createPinia());
  useOrgsStore().items = [{ id: orgId, slug: 'acme', name: 'Acme', role: 'owner', permissions: [] }];
  useOrgsStore().loaded = true;
  setRoute({ path: '/o/acme/settings/roles', params: { org: 'acme' } });
  setKnownKeys('apperror.ROL003');
  client = {
    listRoles: vi.fn().mockResolvedValue({ roles: [viewer] }),
    createRole: vi.fn(),
    updateRole: vi.fn(),
    deleteRole: vi.fn().mockRejectedValue(connectError('ROL003')),
  };
  setClient('$roleClient', client);
  whoami(['*']);
});

describe('roles page', () => {
  it('lists roles with their permission and member counts', async () => {
    const w = await mountPage(Roles);
    await flushPromises();
    expect(client.listRoles).toHaveBeenCalledWith({ orgId });
    const text = w.get('tbody').text();
    expect(text).toContain('Viewer');
    expect(text).toContain('Reads agents');
    expect(text).toContain('2');
  });

  it('keeps a long name from widening the table', async () => {
    const w = await mountPage(Roles);
    await flushPromises();
    expect(w.get('table').classes()).toContain('table-fixed');
    const name = w.get('tbody td span span');
    expect(name.classes()).toEqual(expect.arrayContaining(['min-w-0', 'max-w-xs', 'truncate']));
    expect(w.get('tbody td span span + span').classes()).toEqual(expect.arrayContaining(['line-clamp-2', 'break-words']));
  });

  it('says who holds a role and refuses deleting it until they move', async () => {
    const w = await mountPage(Roles);
    await flushPromises();
    await w.get('button[aria-label^="roles.delete_named"]').trigger('click');
    expect(w.text()).toContain('roles.delete_held|{"name":"Viewer","n":2}');
    const del = w.findAll('button').find(b => b.text() === 'common.delete');
    expect(del!.attributes('disabled')).toBeDefined();
  });

  it('shows ROL003 when a pending invite still holds the role', async () => {
    client.listRoles!.mockResolvedValue({ roles: [create(RoleSchema, { ...viewer, memberCount: 0n })] });
    const w = await mountPage(Roles);
    await flushPromises();
    await w.get('button[aria-label^="roles.delete_named"]').trigger('click');
    expect(w.text()).toContain('roles.delete_confirm|{"name":"Viewer"}');
    await w.findAll('button').find(b => b.text() === 'common.delete')!.trigger('click');
    await flushPromises();
    expect(client.deleteRole).toHaveBeenCalledWith({ id: viewer.id });
    expect(w.text()).toContain('apperror.ROL003');
  });

  it('asks for at least one permission next to the grid', async () => {
    const w = await mountPage(Roles);
    await flushPromises();
    await w.findAll('button').find(b => b.text().includes('roles.create'))!.trigger('click');
    await w.get('dialog[open] input[type=text]').setValue('Empty');
    await w.get('#role-form').trigger('submit');
    expect(client.createRole).not.toHaveBeenCalled();
    expect(w.get('#role-permissions-error').text()).toBe('roles.permissions_required');
  });

  it('copies a built-in role into the grid from the picker', async () => {
    const w = await mountPage(Roles);
    await flushPromises();
    await w.findAll('button').find(b => b.text().includes('roles.create'))!.trigger('click');
    const copy = w.get('dialog[open] select');
    await copy.setValue('member');
    const checked = w.findAll<HTMLInputElement>('dialog[open] input[type=checkbox]').filter(c => c.element.checked).map(c => c.element.value);
    expect(checked).toContain('agent:write');
    expect(checked).not.toContain('member:write');
    expect((copy.element as HTMLSelectElement).value).toBe('');
  });

  it('hides create and edit without role:write', async () => {
    whoami(['member:read']);
    const w = await mountPage(Roles);
    await flushPromises();
    expect(w.text()).toContain('Viewer');
    expect(w.find('button[aria-label^="roles.edit_named"]').exists()).toBe(false);
    expect(w.text()).not.toContain('roles.create');
    expect(w.text()).toContain('roles.owner_only');
  });
});

describe('org nav', () => {
  const Nav = defineComponent({
    setup() {
      const nav = useOrgNav();
      return () => h('ul', nav.value.items.map(i => h('li', i.key)));
    },
  });

  it('shows Roles only with role:write', async () => {
    await useAuthStore().load();
    expect(mount(Nav).text()).toContain('roles');
    setActivePinia(createPinia());
    whoami(['member:read', 'member:write']);
    await useAuthStore().load();
    expect(mount(Nav).text()).not.toContain('roles');
  });
});

describe('role pickers', () => {
  const names = { 'custom:R3StGXR8Z5jdHj6BmyT2a': 'Agent editor' };

  function groups(w: ReturnType<typeof mount>) {
    return w.findAll('optgroup').map(g => [g.attributes('label'), g.findAll('option').map(o => o.text())]);
  }

  it('groups built-in and custom roles in the member picker', () => {
    const row = { userId: 'u', email: 'a@x.io', name: 'A', role: 'member', initials: 'A', self: false, removable: true, roles: ['admin', 'member', 'custom:R3StGXR8Z5jdHj6BmyT2a'] };
    const w = mount(MemberList, { props: { rows: [row], roleNames: names } });
    expect(groups(w)).toEqual([['Built-in', ['Admin', 'Member']], ['Custom', ['Agent editor']]]);
  });

  it('groups built-in and custom roles in the invite picker, with no empty group', () => {
    const w = mount(InviteModal, { props: { open: true, roles: ['admin', 'member', 'custom:R3StGXR8Z5jdHj6BmyT2a'], roleNames: names } });
    expect(groups(w)).toEqual([['Built-in', ['Admin', 'Member']], ['Custom', ['Agent editor']]]);
    const plain = mount(InviteModal, { props: { open: true, roles: ['member'] } });
    expect(groups(plain)).toEqual([['Built-in', ['Member']]]);
  });

  it('lets a long role name wrap in the pending invite badge', () => {
    const invite = { id: 'i', email: 'b@x.io', role: 'custom:R3StGXR8Z5jdHj6BmyT2a', status: 'pending', invitedByName: 'Olga' };
    const w = mount(PendingInvites, { props: { pending: [invite], drafts: [], roleNames: names } });
    const badge = w.findAll('tbody .badge').find(b => b.text() === 'Agent editor');
    expect(badge?.classes()).toEqual(expect.arrayContaining(['h-auto', 'max-w-full', 'whitespace-normal', 'break-words', 'py-0.5']));
  });
});
