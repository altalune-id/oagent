import { create } from '@bufbuild/protobuf';
import { createPinia, setActivePinia } from 'pinia';

import { beforeEach, describe, expect, it, vi } from 'vitest';
import { RoleSchema } from '#gen/role/v1/role_pb';
import { connectError, setClient, setKnownKeys } from '#test/nuxt-globals';
import { toRole, useRolesStore } from './roles';

const org = 'V3StGXR8Z5jdHj6BmyT2a';
const viewerPB = create(RoleSchema, { id: 'R3StGXR8Z5jdHj6BmyT2a', orgId: org, name: 'Viewer', description: 'Reads', permissions: ['agent:read'], memberCount: 2n });
const viewer = { id: 'R3StGXR8Z5jdHj6BmyT2a', name: 'Viewer', description: 'Reads', permissions: ['agent:read'], memberCount: 2 };

describe('useRolesStore', () => {
  beforeEach(() => {
    setActivePinia(createPinia());
  });

  it('converts a role', () => {
    expect(toRole(viewerPB)).toEqual(viewer);
  });

  it('loads, creates, updates and deletes roles of an org', async () => {
    const client = {
      listRoles: vi.fn().mockResolvedValue({ roles: [viewerPB] }),
      createRole: vi.fn().mockResolvedValue({ role: create(RoleSchema, { id: 'R2StGXR8Z5jdHj6BmyT2a', name: 'Auditor', permissions: ['org:read'] }) }),
      updateRole: vi.fn().mockResolvedValue({ role: create(RoleSchema, { id: viewer.id, name: 'Reader', permissions: ['agent:read'] }) }),
      deleteRole: vi.fn().mockResolvedValue({}),
    };
    setClient('$roleClient', client);
    const roles = useRolesStore();
    await roles.load(org);
    expect(client.listRoles).toHaveBeenCalledWith({ orgId: org });
    expect(roles.items).toEqual([viewer]);
    expect(roles.byId(viewer.id)?.name).toBe('Viewer');

    await roles.create(org, { name: 'Auditor', description: '', permissions: ['org:read'] });
    expect(client.createRole).toHaveBeenCalledWith({ orgId: org, name: 'Auditor', description: '', permissions: ['org:read'] });
    expect(roles.items.map(r => r.name)).toEqual(['Auditor', 'Viewer']);

    await roles.update(viewer.id, { name: 'Reader', description: '', permissions: ['agent:read'] });
    expect(roles.byId(viewer.id)?.name).toBe('Reader');
    expect(roles.byId(viewer.id)?.memberCount, 'the count survives an edit').toBe(2);

    await roles.remove(viewer.id);
    expect(client.deleteRole).toHaveBeenCalledWith({ id: viewer.id });
    expect(roles.byId(viewer.id)).toBeUndefined();
  });

  it('shows a load error and treats a missing list as empty', async () => {
    setKnownKeys('apperror.GEN900');
    setClient('$roleClient', { listRoles: vi.fn().mockRejectedValueOnce(connectError('GEN900')).mockResolvedValueOnce({}) });
    const roles = useRolesStore();
    await roles.load(org);
    expect(roles.error).not.toBeNull();
    await roles.load(org);
    expect(roles.error).toBeNull();
    expect(roles.items).toEqual([]);
  });
});
