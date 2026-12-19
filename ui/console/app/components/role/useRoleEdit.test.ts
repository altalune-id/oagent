import { create } from '@bufbuild/protobuf';
import { createPinia, setActivePinia } from 'pinia';
import { beforeEach, describe, expect, it, vi } from 'vitest';

import { RoleSchema } from '#gen/role/v1/role_pb';
import { connectError, setClient, setKnownKeys } from '#test/nuxt-globals';
import { useRolesStore } from '~/stores/roles';
import { expand, groupScopes, useRoleEdit } from './useRoleEdit';

const org = 'CEJfSG6fWkpY2S4t2Y24G';
const viewer = create(RoleSchema, { id: 'R3StGXR8Z5jdHj6BmyT2a', name: 'Viewer', description: 'Reads', permissions: ['agent:read'], memberCount: 1n });

describe('groupScopes', () => {
  it('groups the catalog by resource with the scope label keys', () => {
    const groups = groupScopes();
    const agent = groups.find(g => g.resource === 'agent');
    expect(agent?.scopes.map(s => s.name)).toEqual(['agent:read', 'agent:write']);
    expect(agent?.scopes[0]?.labelKey).toBe('scope.agent_read');
    expect(groups.find(g => g.resource === 'role')?.scopes.map(s => s.name)).toEqual(['role:write']);
    expect(new Set(groups.map(g => g.resource)).size).toBe(groups.length);
  });
});

describe('expand', () => {
  it('turns wildcards into exact catalog names', () => {
    expect(expand(['agent:*', 'org:read'])).toEqual(expect.arrayContaining(['agent:read', 'agent:write', 'org:read']));
    expect(expand(['agent:*'])).not.toContain('agent:*');
    expect(expand(['*'])).toContain('role:write');
  });
});

describe('useRoleEdit', () => {
  let client: Record<string, ReturnType<typeof vi.fn>>;

  beforeEach(() => {
    setActivePinia(createPinia());
    client = {
      listRoles: vi.fn().mockResolvedValue({ roles: [viewer] }),
      createRole: vi.fn().mockResolvedValue({ role: create(RoleSchema, { id: 'R2StGXR8Z5jdHj6BmyT2a', name: 'Lead', permissions: ['member:read'] }) }),
      updateRole: vi.fn().mockResolvedValue({ role: viewer }),
      deleteRole: vi.fn().mockResolvedValue({}),
    };
    setClient('$roleClient', client);
    setKnownKeys('apperror.ROL003');
  });

  it('copies a built-in role into the grid', () => {
    const edit = useRoleEdit(org);
    edit.open();
    edit.copyFrom('member');
    expect(edit.permissions.value).toContain('agent:write');
    expect(edit.permissions.value).not.toContain('member:write');
    expect(edit.permissions.value.every(p => !p.includes('*'))).toBe(true);
  });

  it('creates a role from the form', async () => {
    const edit = useRoleEdit(org);
    edit.open();
    edit.name.value = 'Lead';
    edit.permissions.value = ['member:read'];
    await edit.submit();
    expect(client.createRole).toHaveBeenCalledWith({ orgId: org, name: 'Lead', description: '', permissions: ['member:read'] });
    expect(edit.modalOpen.value).toBe(false);
  });

  it('edits a role, filling the form from it', async () => {
    const roles = useRolesStore();
    await roles.load(org);
    const edit = useRoleEdit(org);
    edit.open(viewer.id);
    expect(edit.name.value).toBe('Viewer');
    expect(edit.permissions.value).toEqual(['agent:read']);
    await edit.submit();
    expect(client.updateRole).toHaveBeenCalledWith({ id: viewer.id, name: 'Viewer', description: 'Reads', permissions: ['agent:read'] });
  });

  it('refuses an empty grid before calling the server', async () => {
    const edit = useRoleEdit(org);
    edit.open();
    edit.name.value = 'Empty';
    await edit.submit();
    expect(client.createRole).not.toHaveBeenCalled();
    expect(edit.fieldErrors.value.permissions).toBe('roles.permissions_required');
  });

  it('shows ROL003 when the role is still in use', async () => {
    client.deleteRole!.mockRejectedValue(connectError('ROL003'));
    const roles = useRolesStore();
    await roles.load(org);
    const edit = useRoleEdit(org);
    edit.askDelete(viewer.id);
    expect((edit.remover.target.value as { name: string }).name).toBe('Viewer');
    await edit.remover.confirm();
    expect(edit.remover.error.value?.message).toBe('apperror.ROL003');
    expect(roles.byId(viewer.id)).toBeDefined();
  });
});
