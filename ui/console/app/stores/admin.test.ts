import { create } from '@bufbuild/protobuf';
import { timestampFromDate } from '@bufbuild/protobuf/wkt';
import { createPinia, setActivePinia } from 'pinia';
import { beforeEach, describe, expect, it, vi } from 'vitest';
import { AdminOrgSchema, AdminProjectSchema, AdminUserSchema, LimitOverrideSchema, LimitRowSchema } from '#gen/admin/v1/admin_pb';
import { AuditEventSchema } from '#gen/org/v1/org_pb';
import { connectError, setClient, setKnownKeys } from '#test/nuxt-globals';
import { useAdminStore } from './admin';

const at = new Date('2026-12-01T10:00:00Z');
const orgId = 'Or4tR7wQ2xKp9VbNc3HzL';
const userId = 'Us4tR7wQ2xKp9VbNc3HzL';

const org = create(AdminOrgSchema, { id: orgId, slug: 'acme', name: 'Acme', plan: 'first', isSystem: false, memberCount: 3n, projectCount: 2n, lastActiveAt: timestampFromDate(at), createdAt: timestampFromDate(at) });
const user = create(AdminUserSchema, { id: userId, email: 'ann@example.com', name: 'Ann', orgCount: 2n, staff: false, lastSignInAt: timestampFromDate(at), createdAt: timestampFromDate(at) });
const suspended = create(AdminUserSchema, { ...user, suspendedAt: timestampFromDate(at) });
const row = create(LimitRowSchema, { key: 'org.projects', subjectKind: 'org', defaultValue: 4n, planValue: -1n, effective: -1n });
const override = create(LimitOverrideSchema, { subjectKind: 'org', subjectId: orgId, subjectName: 'Acme', key: 'org.members', value: 20n });

function client(over: Record<string, ReturnType<typeof vi.fn>> = {}) {
  const c = {
    listOrgs: vi.fn().mockResolvedValue({ orgs: [org] }),
    getOrg: vi.fn().mockResolvedValue({ org, ownerEmails: ['olga@example.com'], projects: [create(AdminProjectSchema, { id: 'Pr4tR7wQ2xKp9VbNc3HzL', slug: 'support', name: 'Support', createdAt: timestampFromDate(at) })] }),
    listUsers: vi.fn().mockResolvedValue({ users: [user] }),
    suspendUser: vi.fn().mockResolvedValue({ user: suspended }),
    unsuspendUser: vi.fn().mockResolvedValue({ user }),
    listLimits: vi.fn().mockResolvedValue({ limits: [row], overrides: [override], plans: ['first', 'pro'] }),
    listPlatformActivity: vi.fn().mockResolvedValue({ events: [create(AuditEventSchema, { id: 'e1', action: 'user.suspended', occurredAt: timestampFromDate(at) })], nextPageToken: 'p2' }),
    ...over,
  };
  setClient('$adminClient', c);
  return c;
}

describe('useAdminStore', () => {
  beforeEach(() => {
    setActivePinia(createPinia());
  });

  it('maps organizations with numbers and dates', async () => {
    client();
    const admin = useAdminStore();
    await admin.loadOrgs();
    expect(admin.orgs).toEqual([{ id: orgId, slug: 'acme', name: 'Acme', plan: 'first', isSystem: false, memberCount: 3, projectCount: 2, lastActiveAt: at, createdAt: at }]);
    expect(admin.orgBySlug('acme')?.id).toBe(orgId);
    expect(admin.orgBySlug('nope')).toBeUndefined();
  });

  it('loads organizations once until asked again', async () => {
    const c = client();
    const admin = useAdminStore();
    await Promise.all([admin.ensureOrgs(), admin.ensureOrgs()]);
    await admin.ensureOrgs();
    expect(c.listOrgs).toHaveBeenCalledTimes(1);
  });

  it('loads one organization with its projects', async () => {
    const c = client();
    const admin = useAdminStore();
    await admin.loadOrg(orgId);
    expect(c.getOrg).toHaveBeenCalledWith({ orgId });
    expect(admin.detail?.org.name).toBe('Acme');
    expect(admin.detail?.owners).toEqual(['olga@example.com']);
    expect(admin.detail?.projects).toEqual([{ id: 'Pr4tR7wQ2xKp9VbNc3HzL', slug: 'support', name: 'Support', createdAt: at }]);
  });

  it('maps users and replaces one after suspend and unsuspend', async () => {
    const c = client();
    const admin = useAdminStore();
    await admin.loadUsers();
    expect(admin.users).toEqual([{ id: userId, email: 'ann@example.com', name: 'Ann', orgCount: 2, staff: false, lastSignInAt: at, suspendedAt: undefined, createdAt: at }]);
    await admin.suspend(userId, ' spam ');
    expect(c.suspendUser).toHaveBeenCalledWith({ userId, reason: 'spam' });
    expect(admin.users[0]!.suspendedAt).toEqual(at);
    await admin.unsuspend(userId);
    expect(c.unsuspendUser).toHaveBeenCalledWith({ userId });
    expect(admin.users[0]!.suspendedAt).toBeUndefined();
  });

  it('maps limits, keeping an unset plan value apart from unlimited', async () => {
    const c = client();
    const admin = useAdminStore();
    await admin.loadLimits('first');
    expect(c.listLimits).toHaveBeenCalledWith({ plan: 'first' });
    expect(admin.plans).toEqual(['first', 'pro']);
    expect(admin.limits).toEqual([{ key: 'org.projects', subjectKind: 'org', defaultValue: 4, planValue: -1, effective: -1 }]);
    expect(admin.overrides).toEqual([{ subjectKind: 'org', subjectId: orgId, subjectName: 'Acme', key: 'org.members', value: 20 }]);

    c.listLimits.mockResolvedValueOnce({ limits: [create(LimitRowSchema, { key: 'org.members', subjectKind: 'org', defaultValue: 5n, effective: 5n })], overrides: [] });
    await admin.loadLimits('first');
    expect(admin.limits[0]!.planValue).toBeUndefined();
  });

  it('pages platform activity', async () => {
    const c = client();
    const admin = useAdminStore();
    await admin.loadActivity();
    expect(c.listPlatformActivity).toHaveBeenLastCalledWith({ pageSize: 50 });
    expect(admin.activity.map(e => e.action)).toEqual(['user.suspended']);
    c.listPlatformActivity.mockResolvedValueOnce({ events: [create(AuditEventSchema, { id: 'e2', action: 'limit.set' })], nextPageToken: '' });
    await admin.loadMoreActivity();
    expect(c.listPlatformActivity).toHaveBeenLastCalledWith({ pageSize: 50, pageToken: 'p2' });
    expect(admin.activity.map(e => e.id)).toEqual(['e1', 'e2']);
    await admin.loadMoreActivity();
    expect(c.listPlatformActivity).toHaveBeenCalledTimes(2);
  });

  it('keeps the list and reports a failed next page apart', async () => {
    const c = client();
    const admin = useAdminStore();
    await admin.loadActivity();
    c.listPlatformActivity.mockRejectedValueOnce(connectError('GEN900'));
    await admin.loadMoreActivity();
    expect(admin.activity).toHaveLength(1);
    expect(admin.errors.activity).toBeNull();
    expect(admin.moreError).not.toBeNull();
  });

  it('surfaces SUP004 through the error messages on every load', async () => {
    setKnownKeys('apperror.SUP004');
    const refused = vi.fn().mockRejectedValue(connectError('SUP004'));
    client({ listOrgs: refused, getOrg: refused, listUsers: refused, listLimits: refused, listPlatformActivity: refused });
    const admin = useAdminStore();
    await Promise.all([admin.loadOrgs(), admin.loadOrg(orgId), admin.loadUsers(), admin.loadLimits('first'), admin.loadActivity()]);
    for (const key of ['orgs', 'org', 'users', 'limits', 'activity'] as const) {
      expect(admin.errors[key]?.message).toBe('apperror.SUP004');
      expect(admin.loading[key]).toBe(false);
    }
    expect(admin.detail).toBeNull();
  });
});
