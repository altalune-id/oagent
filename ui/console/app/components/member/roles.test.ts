import type { Role } from './roles';

import { describe, expect, it } from 'vitest';
import { canChange, canRemove, covers, inviteRoles, roleKey, roleOptions, roles, splitKey } from './roles';

// Same rows as member.Authorize's table test (internal/org/member/rules_test.go), minus the operator: the console viewer is always a person.
const viewers: Record<string, string> = { 'owner': 'owner', 'admin': 'admin', 'member': 'member', 'non-member': '' };

function want(viewer: string, from: Role, to: Role | ''): boolean {
  switch (viewer) {
    case 'owner':
      return true;
    case 'admin':
      return from !== 'owner' && to !== 'owner';
    default:
      return false;
  }
}

describe('canChange and canRemove', () => {
  for (const [name, role] of Object.entries(viewers)) {
    for (const from of roles) {
      for (const to of [...roles, ''] as (Role | '')[]) {
        it(`${name}: ${from} -> "${to}"`, () => {
          const viewer = { userId: 'v', role };
          const target = { userId: 't', role: from };
          const got = to === '' ? canRemove(viewer, target) : canChange(viewer, target, to);
          expect(got).toBe(want(name, from, to));
        });
      }
    }
  }

  for (const self of roles) {
    for (const to of [...roles, ''] as (Role | '')[]) {
      it(`self ${self} -> "${to}" is refused`, () => {
        const viewer = { userId: 'v', role: self };
        const target = { userId: 'v', role: self };
        expect(to === '' ? canRemove(viewer, target) : canChange(viewer, target, to)).toBe(false);
      });
    }
  }

  for (const role of Object.values(viewers)) {
    it(`${role || 'non-member'} cannot set an unknown role`, () => {
      expect(canChange({ userId: 'v', role }, { userId: 't', role: 'member' }, 'root')).toBe(false);
    });
  }

  it('refuses a viewer with no user id', () => {
    expect(canRemove({ userId: '', role: 'owner' }, { userId: '', role: 'member' })).toBe(false);
  });
});

describe('inviteRoles', () => {
  it('lets owners invite to any role and admins to admin or member', () => {
    expect(inviteRoles({ userId: 'v', role: 'owner' })).toEqual(['owner', 'admin', 'member']);
    expect(inviteRoles({ userId: 'v', role: 'admin' })).toEqual(['admin', 'member']);
    expect(inviteRoles({ userId: 'v', role: 'member' })).toEqual([]);
    expect(inviteRoles({ userId: 'v', role: '' })).toEqual([]);
  });
});

describe('roleOptions', () => {
  it('lists the roles the viewer may set, including the current one', () => {
    expect(roleOptions({ userId: 'v', role: 'owner' }, { userId: 't', role: 'member' })).toEqual(['owner', 'admin', 'member']);
    expect(roleOptions({ userId: 'v', role: 'admin' }, { userId: 't', role: 'member' })).toEqual(['admin', 'member']);
    expect(roleOptions({ userId: 'v', role: 'admin' }, { userId: 't', role: 'owner' })).toEqual([]);
    expect(roleOptions({ userId: 'v', role: 'member' }, { userId: 't', role: 'admin' })).toEqual([]);
    expect(roleOptions({ userId: 'v', role: 'owner' }, { userId: 'v', role: 'owner' })).toEqual([]);
  });
});

describe('custom roles', () => {
  const custom = [
    { id: 'r1', name: 'Viewer', permissions: ['agent:read'] },
    { id: 'r2', name: 'Wide', permissions: ['org:write'] },
    { id: 'r3', name: 'Lead', permissions: ['member:read', 'member:write', 'agent:read'] },
  ];

  it('keys a custom role by its id', () => {
    expect(roleKey('custom', 'r1')).toBe('custom:r1');
    expect(roleKey('admin')).toBe('admin');
    expect(splitKey('custom:r1')).toEqual({ role: 'custom', roleId: 'r1' });
    expect(splitKey('member')).toEqual({ role: 'member', roleId: '' });
  });

  it('compares permissions by what they cover, like scope.Covers', () => {
    expect(covers(['agent:*'], ['agent:read', 'agent:write'])).toBe(true);
    expect(covers(['agent:read'], ['agent:*'])).toBe(false);
    expect(covers(['*'], ['org:write'])).toBe(true);
  });

  it('lists built-in roles first, then the custom roles the viewer covers', () => {
    expect(inviteRoles({ userId: 'v', role: 'owner' }, custom)).toEqual(['owner', 'admin', 'member', 'custom:r1', 'custom:r2', 'custom:r3']);
    expect(inviteRoles({ userId: 'v', role: 'admin' }, custom)).toEqual(['admin', 'member', 'custom:r1', 'custom:r3']);
  });

  it('judges a custom viewer and a custom target by their permissions', () => {
    const lead = { userId: 'v', role: 'custom', roleId: 'r3' };
    expect(canChange(lead, { userId: 't', role: 'custom', roleId: 'r1' }, 'member', custom)).toBe(false);
    expect(canRemove(lead, { userId: 't', role: 'custom', roleId: 'r1' }, custom)).toBe(true);
    expect(canRemove(lead, { userId: 't', role: 'member' }, custom)).toBe(false);
    expect(canChange({ userId: 'v', role: 'admin' }, { userId: 't', role: 'custom', roleId: 'r2' }, 'member', custom)).toBe(false);
    expect(roleOptions({ userId: 'v', role: 'admin' }, { userId: 't', role: 'member' }, custom)).toEqual(['admin', 'member', 'custom:r1', 'custom:r3']);
  });

  it('refuses an unknown custom role', () => {
    expect(canChange({ userId: 'v', role: 'owner' }, { userId: 't', role: 'member' }, 'custom:gone', custom)).toBe(false);
  });
});
