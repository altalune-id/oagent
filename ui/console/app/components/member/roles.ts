import scopes from '@shared/scope/scopes.json';
import { grants } from '~/components/apikey/personal/grants';

export type Role = 'owner' | 'admin' | 'member';

export const roles: Role[] = ['owner', 'admin', 'member'];

export interface CustomRole {
  id: string;
  name: string;
  permissions: string[];
}

// role is '' when the person is not a member of the org; roleId names a custom role.
export interface Party {
  userId: string;
  role: string;
  roleId?: string;
}

// Mirrors member.BuiltinPermissions (internal/org/member/permissions.go).
export const builtinPermissions: Record<Role, string[]> = {
  owner: ['*'],
  admin: [
    'org:read',
    'project:*',
    'agent:*',
    'webhook:*',
    'member:*',
    'apikey:*',
    'provider:*',
    'mcpserver:*',
    'run:*',
    'thread:read',
    'channel:*',
    'approval:decide',
    'knowledge:*',
    'memory:*',
    'enduser:write',
  ],
  member: [
    'org:read',
    'project:read',
    'agent:*',
    'webhook:*',
    'member:read',
    'apikey:read',
    'provider:read',
    'mcpserver:read',
    'run:*',
    'thread:read',
    'channel:read',
    'approval:decide',
    'knowledge:read',
    'memory:read',
  ],
};

// roleKey is the picker value of a role: the built-in name, or custom:<public id>.
export function roleKey(role: string, roleId = ''): string {
  return role === 'custom' ? `custom:${roleId}` : role;
}

export function splitKey(key: string): { role: string, roleId: string } {
  return key.startsWith('custom:') ? { role: 'custom', roleId: key.slice('custom:'.length) } : { role: key, roleId: '' };
}

function isRole(role: string): role is Role {
  return (roles as string[]).includes(role);
}

// permissionsOf is null for an unknown role, so nothing is allowed against it.
function permissionsOf(p: { role: string, roleId?: string }, custom: CustomRole[]): string[] | null {
  if (isRole(p.role)) {
    return builtinPermissions[p.role];
  }
  if (p.role === 'custom') {
    return custom.find(r => r.id === p.roleId)?.permissions ?? null;
  }
  return p.role === '' ? [] : null;
}

// Same as scope.Covers in Go: have grants every catalog permission want grants.
export function covers(have: string[], want: string[]): boolean {
  return scopes.every(s => !grants(want, s.name) || grants(have, s.name));
}

// Mirrors member.Authorize (internal/org/member/rules.go) to hide controls; the server stays the authority.
function allowed(viewer: Party, target: Party, to: string, custom: CustomRole[]): boolean {
  if (!viewer.userId || viewer.userId === target.userId) {
    return false;
  }
  const have = permissionsOf(viewer, custom) ?? [];
  const from = permissionsOf(target, custom);
  if (!grants(have, 'member:write') || from === null || !covers(have, from)) {
    return false;
  }
  if (to === '') {
    return true;
  }
  const next = permissionsOf(splitKey(to), custom);
  return next !== null && covers(have, next);
}

export function canChange(viewer: Party, target: Party, to: string, custom: CustomRole[] = []): boolean {
  return to !== '' && allowed(viewer, target, to, custom);
}

export function canRemove(viewer: Party, target: Party, custom: CustomRole[] = []): boolean {
  return allowed(viewer, target, '', custom);
}

function keys(custom: CustomRole[]): string[] {
  return [...roles, ...custom.map(r => roleKey('custom', r.id))];
}

// Mirrors invite.Authorize (internal/org/invite/rules.go): you invite only to a role you hold all of.
export function inviteRoles(viewer: Party, custom: CustomRole[] = []): string[] {
  const have = permissionsOf(viewer, custom) ?? [];
  if (!grants(have, 'member:write')) {
    return [];
  }
  return keys(custom).filter(k => covers(have, permissionsOf(splitKey(k), custom) ?? ['*']));
}

// groupRoles splits picker keys into the built-in and the custom group, leaving out an empty one.
export function groupRoles(keys: string[] = []): { key: 'builtin' | 'custom', roles: string[] }[] {
  const custom = keys.filter(k => k.startsWith('custom:'));
  const builtin = keys.filter(k => !k.startsWith('custom:'));
  return [
    ...(builtin.length > 0 ? [{ key: 'builtin' as const, roles: builtin }] : []),
    ...(custom.length > 0 ? [{ key: 'custom' as const, roles: custom }] : []),
  ];
}

// roleOptions is empty when the viewer may not change the target's role at all.
export function roleOptions(viewer: Party, target: Party, custom: CustomRole[] = []): string[] {
  return keys(custom).filter(k => canChange(viewer, target, k, custom));
}
