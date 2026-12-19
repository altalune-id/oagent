import { timestampFromDate } from '@bufbuild/protobuf/wkt';
import { createPinia, setActivePinia } from 'pinia';
import { beforeEach, describe, expect, it, vi } from 'vitest';
import { connectError, navigateTo, setClient, setKnownKeys } from '#test/nuxt-globals';
import { useAuthStore } from '~/stores/auth';
import { useOrgsStore } from '~/stores/orgs';
import { useSupportStart } from './useSupportStart';

const orgId = 'B6rTn2YkM8wQz3XpN5vGd';
const support = { orgId, orgSlug: 'acme', orgName: 'Acme', reason: 'ticket 42', mode: 'read', expiresAt: timestampFromDate(new Date('2026-12-18T11:00:00Z')) };

function setup(startSupport = vi.fn().mockResolvedValue({ support })) {
  const whoami = vi.fn().mockResolvedValueOnce({ source: 'oidc', userId: 'u1', staff: true }).mockResolvedValue({ source: 'oidc', userId: 'u1', staff: true, support, activeOrgSlug: 'acme' });
  setClient('$authClient', { whoami });
  setClient('$orgClient', { listOrgs: vi.fn().mockResolvedValue({ orgs: [] }) });
  setClient('$adminClient', { startSupport });
  return startSupport;
}

describe('useSupportStart', () => {
  beforeEach(() => {
    setActivePinia(createPinia());
  });

  it('needs a reason before it sends anything', async () => {
    const start = setup();
    const s = useSupportStart(orgId);
    s.show();
    expect(s.open.value).toBe(true);
    await s.submit();
    expect(start).not.toHaveBeenCalled();
    expect(s.errors.value.reason).toBeTruthy();
  });

  it('enters: reloads me, shows the support org and routes to it', async () => {
    const start = setup();
    await useAuthStore().load();
    const s = useSupportStart(orgId);
    s.show();
    s.reason.value = '  ticket 42 ';
    await s.submit();
    expect(start).toHaveBeenCalledWith({ orgId, reason: 'ticket 42' });
    expect(useAuthStore().me?.support?.orgSlug).toBe('acme');
    expect(useOrgsStore().bySlug('acme')?.id).toBe(orgId);
    expect(navigateTo).toHaveBeenCalledWith('/o/acme');
    expect(s.open.value).toBe(false);
  });

  it('enters once however often it is asked while busy, and refuses an over-long reason', async () => {
    const start = setup();
    await useAuthStore().load();
    const s = useSupportStart(orgId);
    s.show();
    s.reason.value = 'x'.repeat(501);
    await s.submit();
    expect(start).not.toHaveBeenCalled();
    expect(s.errors.value.reason).toContain('validation.too_long');
    s.reason.value = 'ticket 42';
    await Promise.all([s.submit(), s.submit()]);
    expect(start).toHaveBeenCalledTimes(1);
  });

  it('shows SUP002 in the dialog and stays open', async () => {
    setKnownKeys('apperror.SUP002_member');
    setup(vi.fn().mockRejectedValue(connectError('SUP002', { reason: 'member' })));
    const s = useSupportStart(orgId);
    s.show();
    s.reason.value = 'ticket 42';
    await s.submit();
    expect(s.error.value?.message).toBe('apperror.SUP002_member');
    expect(s.open.value).toBe(true);
    expect(s.busy.value).toBe(false);
    s.hide();
    expect(s.open.value).toBe(false);
  });
});
