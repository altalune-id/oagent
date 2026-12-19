import { timestampFromDate } from '@bufbuild/protobuf/wkt';
import { createPinia, setActivePinia } from 'pinia';
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest';
import { connectError, navigateTo, setClient, setKnownKeys } from '#test/nuxt-globals';
import { useNow } from '~/composables/useNow';
import { useAuthStore } from '~/stores/auth';
import { useOrgsStore } from '~/stores/orgs';
import { endedVisit, endSupport, useSupport } from './useSupport';

const now = new Date('2026-12-18T10:00:00Z');
const support = { orgId: 'Or4tR7wQ2xKp9VbNc3HzL', orgSlug: 'acme', orgName: 'Acme', reason: 'ticket 42', mode: 'read', expiresAt: timestampFromDate(new Date(now.getTime() + 42 * 60_000 + 5_000)) };

function setup(over: Record<string, ReturnType<typeof vi.fn>> = {}) {
  const whoami = vi.fn().mockResolvedValue({ source: 'oidc', userId: 'u1', staff: true, support, activeOrgSlug: 'acme' });
  setClient('$authClient', { whoami });
  const listOrgs = vi.fn().mockResolvedValue({ orgs: [{ id: 'Sy4tR7wQ2xKp9VbNc3HzL', slug: 'system', name: 'System' }] });
  setClient('$orgClient', { listOrgs });
  const admin = {
    exitSupport: vi.fn().mockResolvedValue({}),
    renewSupport: vi.fn().mockResolvedValue({ support: { ...support, reason: 'ticket 43' } }),
    ...over,
  };
  setClient('$adminClient', admin);
  return { whoami, listOrgs, admin };
}

describe('useSupport', () => {
  beforeEach(async () => {
    setActivePinia(createPinia());
    vi.useFakeTimers({ toFake: ['Date'] });
    vi.setSystemTime(now);
    useNow().value = now;
  });

  afterEach(() => {
    vi.useRealTimers();
  });

  it('reads the live session and counts the minutes left', async () => {
    setup();
    await useAuthStore().load();
    const s = useSupport();
    expect(s.active.value?.orgName).toBe('Acme');
    expect(s.minutesLeft.value).toBe(43);
    useNow().value = new Date(now.getTime() + 50 * 60_000);
    expect(s.minutesLeft.value).toBe(0);
  });

  it('counts from the real time when the shared clock has not ticked yet', async () => {
    setup();
    await useAuthStore().load();
    vi.setSystemTime(new Date(now.getTime() + 10 * 60_000));
    expect(useSupport().minutesLeft.value).toBe(33);
  });

  it('is inactive without a session', async () => {
    setClient('$authClient', { whoami: vi.fn().mockResolvedValue({ source: 'oidc', userId: 'u1' }) });
    await useAuthStore().load();
    const s = useSupport();
    expect(s.active.value).toBeNull();
    expect(s.minutesLeft.value).toBe(0);
  });

  it('exits: calls ExitSupport, reloads me and the orgs, and routes to the organizations list', async () => {
    const { whoami, listOrgs, admin } = setup();
    await useAuthStore().load();
    whoami.mockResolvedValueOnce({ source: 'oidc', userId: 'u1', staff: true });
    await useSupport().exit();
    expect(admin.exitSupport).toHaveBeenCalledWith({});
    expect(useAuthStore().me?.support).toBeUndefined();
    expect(listOrgs).toHaveBeenCalled();
    expect(useOrgsStore().bySlug('acme')).toBeUndefined();
    expect(navigateTo).toHaveBeenCalledWith('/admin/orgs');
  });

  it('keeps the banner and shows why when exit fails', async () => {
    setKnownKeys('apperror.GEN900');
    setup({ exitSupport: vi.fn().mockRejectedValue(connectError('GEN900')) });
    await useAuthStore().load();
    const s = useSupport();
    await s.exit();
    expect(s.exitError.value?.message).toBe('apperror.GEN900');
    expect(s.exiting.value).toBe(false);
    expect(navigateTo).not.toHaveBeenCalled();
  });

  it('asks a new reason before renewing, and refuses a blank one', async () => {
    const { admin, whoami } = setup();
    await useAuthStore().load();
    whoami.mockResolvedValueOnce({ source: 'oidc', userId: 'u1', staff: true, support: { ...support, reason: 'ticket 43' } });
    const s = useSupport();
    s.showRenew();
    expect(s.renewOpen.value).toBe(true);
    s.reason.value = '   ';
    await s.renew();
    expect(admin.renewSupport).not.toHaveBeenCalled();
    expect(s.errors.value.reason).toBeTruthy();

    s.reason.value = ' ticket 43 ';
    await s.renew();
    expect(admin.renewSupport).toHaveBeenCalledWith({ reason: 'ticket 43' });
    expect(useAuthStore().me?.support?.reason).toBe('ticket 43');
    expect(s.renewOpen.value).toBe(false);
  });

  it('renews once however often it is asked while busy', async () => {
    const { admin } = setup();
    await useAuthStore().load();
    const s = useSupport();
    s.showRenew();
    s.reason.value = 'more time';
    await Promise.all([s.renew(), s.renew()]);
    expect(admin.renewSupport).toHaveBeenCalledTimes(1);
  });

  it('refuses a reason over 500 characters with an error under the field', async () => {
    const { admin } = setup();
    await useAuthStore().load();
    const s = useSupport();
    s.showRenew();
    s.reason.value = 'x'.repeat(501);
    await s.renew();
    expect(admin.renewSupport).not.toHaveBeenCalled();
    expect(s.errors.value.reason).toContain('validation.too_long');
  });

  it('remembers which visit ended, so its pages can say so', async () => {
    setup();
    await useAuthStore().load();
    expect(endedVisit('acme')).toBe(false);
    await endSupport();
    expect(endedVisit('acme')).toBe(true);
    expect(endedVisit('other')).toBe(false);
  });

  it('shows SUP003 when the session already ended', async () => {
    setKnownKeys('apperror.SUP003');
    setup({ renewSupport: vi.fn().mockRejectedValue(connectError('SUP003')) });
    await useAuthStore().load();
    const s = useSupport();
    s.showRenew();
    s.reason.value = 'more time';
    await s.renew();
    expect(s.renewError.value?.message).toBe('apperror.SUP003');
    expect(s.renewOpen.value).toBe(true);
    s.hideRenew();
    expect(s.renewOpen.value).toBe(false);
  });
});
