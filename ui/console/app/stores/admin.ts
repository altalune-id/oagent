import type { Timestamp } from '@bufbuild/protobuf/wkt';
import type { ShownError } from '#base/lib/apperror/message';
import type { AdminOrg as AdminOrgPB, AdminProject as AdminProjectPB, AdminUser as AdminUserPB, LimitOverride as LimitOverridePB, LimitRow as LimitRowPB } from '#gen/admin/v1/admin_pb';
import type { ActivityEvent } from '~/stores/activity';
import { timestampDate } from '@bufbuild/protobuf/wkt';
import { reactive } from 'vue';
import { useErrorMessage } from '#base/composables/useErrorMessage';
import { toEvent } from '~/stores/activity';

export interface AdminOrg {
  id: string;
  slug: string;
  name: string;
  plan: string;
  isSystem: boolean;
  memberCount: number;
  projectCount: number;
  lastActiveAt?: Date;
  createdAt?: Date;
}

export interface AdminProject {
  id: string;
  slug: string;
  name: string;
  createdAt?: Date;
}

export interface AdminUser {
  id: string;
  email: string;
  name: string;
  orgCount: number;
  staff: boolean;
  lastSignInAt?: Date;
  suspendedAt?: Date;
  createdAt?: Date;
}

export interface LimitRow {
  key: string;
  subjectKind: string;
  defaultValue: number;
  planValue?: number;
  effective: number;
}

export interface LimitOverride {
  subjectKind: string;
  subjectId: string;
  subjectName: string;
  key: string;
  value: number;
}

type Section = 'orgs' | 'org' | 'users' | 'limits' | 'activity';

const pageSize = 50;

function date(ts?: Timestamp): Date | undefined {
  return ts ? timestampDate(ts) : undefined;
}

function toOrg(o: AdminOrgPB): AdminOrg {
  return { id: o.id, slug: o.slug, name: o.name, plan: o.plan, isSystem: o.isSystem, memberCount: Number(o.memberCount), projectCount: Number(o.projectCount), lastActiveAt: date(o.lastActiveAt), createdAt: date(o.createdAt) };
}

function toProject(p: AdminProjectPB): AdminProject {
  return { id: p.id, slug: p.slug, name: p.name, createdAt: date(p.createdAt) };
}

// toAdminUser maps an admin user to its plain form.
export function toAdminUser(u: AdminUserPB): AdminUser {
  return { id: u.id, email: u.email, name: u.name, orgCount: Number(u.orgCount), staff: u.staff, lastSignInAt: date(u.lastSignInAt), suspendedAt: date(u.suspendedAt), createdAt: date(u.createdAt) };
}

// toLimitRow maps one limit key's values; -1 means unlimited and an absent plan value means the plan leaves it to the default.
export function toLimitRow(r: LimitRowPB): LimitRow {
  return { key: r.key, subjectKind: r.subjectKind, defaultValue: Number(r.defaultValue), planValue: r.planValue === undefined ? undefined : Number(r.planValue), effective: Number(r.effective) };
}

function toOverride(o: LimitOverridePB): LimitOverride {
  return { subjectKind: o.subjectKind, subjectId: o.subjectId, subjectName: o.subjectName, key: o.key, value: Number(o.value) };
}

// useAdminStore holds the staff-only platform views: organizations, users, limits and platform activity.
export const useAdminStore = defineStore('admin', () => {
  const { $adminClient: client } = useNuxtApp();
  const errorMessage = useErrorMessage();
  const orgs = ref<AdminOrg[]>([]);
  const orgsLoaded = ref(false);
  const detail = ref<{ org: AdminOrg, owners: string[], projects: AdminProject[] } | null>(null);
  const plans = ref<string[]>([]);
  const users = ref<AdminUser[]>([]);
  const limits = ref<LimitRow[]>([]);
  const overrides = ref<LimitOverride[]>([]);
  const activity = ref<ActivityEvent[]>([]);
  const nextPageToken = ref('');
  const moreError = ref<ShownError | null>(null);
  const loading = reactive<Record<Section, boolean>>({ orgs: false, org: false, users: false, limits: false, activity: false });
  const errors = reactive<Record<Section, ShownError | null>>({ orgs: null, org: null, users: null, limits: null, activity: null });
  let inflight: Promise<void> | null = null;

  async function run(section: Section, fallbackKey: string, fn: () => Promise<void>) {
    loading[section] = true;
    errors[section] = null;
    try {
      await fn();
    } catch (e) {
      errors[section] = errorMessage(e, fallbackKey);
    } finally {
      loading[section] = false;
    }
  }

  function loadOrgs() {
    return run('orgs', 'error.load_orgs', async () => {
      const res = await client.listOrgs({});
      orgs.value = res.orgs.map(toOrg);
      orgsLoaded.value = true;
    });
  }

  function ensureOrgs() {
    if (orgsLoaded.value) {
      return Promise.resolve();
    }
    inflight ??= loadOrgs().finally(() => {
      inflight = null;
    });
    return inflight;
  }

  function orgBySlug(slug: string) {
    return orgs.value.find(o => o.slug === slug);
  }

  function loadOrg(orgId: string) {
    detail.value = null;
    return run('org', 'error.load_orgs', async () => {
      const res = await client.getOrg({ orgId });
      detail.value = res.org ? { org: toOrg(res.org), owners: [...res.ownerEmails], projects: res.projects.map(toProject) } : null;
    });
  }

  function loadUsers() {
    return run('users', 'error.admin_load_users', async () => {
      const res = await client.listUsers({});
      users.value = res.users.map(toAdminUser);
    });
  }

  function replaceUser(u?: AdminUserPB) {
    if (u) {
      const next = toAdminUser(u);
      users.value = users.value.map(x => (x.id === next.id ? next : x));
    }
  }

  async function suspend(userId: string, reason = '') {
    replaceUser((await client.suspendUser({ userId, reason: reason.trim() })).user);
  }

  async function unsuspend(userId: string) {
    replaceUser((await client.unsuspendUser({ userId })).user);
  }

  function loadLimits(plan: string) {
    return run('limits', 'error.admin_load_limits', async () => {
      const res = await client.listLimits({ plan });
      limits.value = res.limits.map(toLimitRow);
      overrides.value = res.overrides.map(toOverride);
      plans.value = [...res.plans];
    });
  }

  async function fetchActivity(pageToken: string) {
    const res = await client.listPlatformActivity({ pageSize, ...(pageToken ? { pageToken } : {}) });
    const page = res.events.map(toEvent);
    activity.value = pageToken ? [...activity.value, ...page] : page;
    nextPageToken.value = res.nextPageToken;
  }

  function loadActivity() {
    moreError.value = null;
    return run('activity', 'error.load_activity', () => fetchActivity(''));
  }

  async function loadMoreActivity() {
    if (!nextPageToken.value) {
      return;
    }
    moreError.value = null;
    loading.activity = true;
    try {
      await fetchActivity(nextPageToken.value);
    } catch (e) {
      moreError.value = errorMessage(e, 'error.load_activity');
    } finally {
      loading.activity = false;
    }
  }

  return {
    orgs,
    detail,
    plans,
    users,
    limits,
    overrides,
    activity,
    nextPageToken,
    moreError,
    loading,
    errors,
    loadOrgs,
    ensureOrgs,
    orgBySlug,
    loadOrg,
    loadUsers,
    suspend,
    unsuspend,
    loadLimits,
    loadActivity,
    loadMoreActivity,
  };
});
