import { createPinia, setActivePinia } from 'pinia';
import { beforeEach, describe, expect, it, vi } from 'vitest';

import { connectError, deferred, fakeStorage, navigateTo, setClient, setKnownKeys } from '#test/nuxt-globals';
import { useOrgsStore } from '~/stores/orgs';
import { useMyInvites } from './useMyInvites';

const org = { id: 'V3StGXR8Z5jdHj6BmyT2a', slug: 'acme', name: 'Acme' };
const project = { id: 'x6MH9WPWjktMwCBKHy4pF', orgId: org.id, slug: 'default', name: 'Default' };
const invite = { id: 'YeDxg2kMYznPJJG3wVmjj', orgId: org.id, orgName: 'Acme', role: 'member', roleName: '', inviterName: 'Ivan', expiresAt: undefined };

describe('useMyInvites', () => {
  let listMyInvites: ReturnType<typeof vi.fn>;
  let acceptMyInvite: ReturnType<typeof vi.fn>;

  beforeEach(() => {
    setActivePinia(createPinia());
    vi.stubGlobal('localStorage', fakeStorage());
    navigateTo.mockClear();
    listMyInvites = vi.fn().mockResolvedValue({ invites: [invite] });
    acceptMyInvite = vi.fn().mockResolvedValue({ org });
    setClient('$authClient', {
      whoami: vi.fn().mockResolvedValue({ source: 'local', userId: 'u1', orgCreation: true }),
      setActiveOrg: vi.fn().mockResolvedValue({}),
      listMyInvites,
      acceptMyInvite,
    });
    setClient('$orgClient', { listOrgs: vi.fn().mockResolvedValue({ orgs: [org] }) });
    setClient('$projectClient', { listProjects: vi.fn().mockResolvedValue({ projects: [project] }) });
  });

  it('loads the invites', async () => {
    const { items, load } = useMyInvites();
    await load();
    expect(items.value).toEqual([invite]);
  });

  it('shows a load error', async () => {
    listMyInvites.mockRejectedValue(new Error('down'));
    const { items, error, load } = useMyInvites();
    await load();
    expect(error.value?.message).toBe('error.load_invites');
    expect(items.value).toEqual([]);
  });

  it('accepts, reloads the orgs and lands on the joined org', async () => {
    const calls: string[] = [];
    const orgs = useOrgsStore();
    vi.spyOn(orgs, 'load').mockImplementation(async () => {
      calls.push('orgs.load');
      orgs.add(org);
    });
    acceptMyInvite.mockImplementation(async () => {
      calls.push('acceptMyInvite');
      return { org };
    });
    navigateTo.mockImplementation(async () => {
      calls.push('navigateTo');
    });
    const { accept, accepting } = useMyInvites();
    await accept(invite.id);
    expect(acceptMyInvite).toHaveBeenCalledWith({ inviteId: invite.id });
    expect(calls).toEqual(['acceptMyInvite', 'orgs.load', 'navigateTo']);
    expect(navigateTo).toHaveBeenCalledWith('/o/acme/projects/default', { replace: true });
    expect(accepting.value).toBe('');
  });

  it('ignores a second accept while one runs', async () => {
    const gate = deferred<{ org: typeof org }>();
    acceptMyInvite.mockReturnValue(gate.promise);
    const { accept, accepting } = useMyInvites();
    const first = accept(invite.id);
    expect(accepting.value).toBe(invite.id);
    await accept('other');
    expect(acceptMyInvite).toHaveBeenCalledTimes(1);
    gate.resolve({ org });
    await first;
  });

  it('reloads the list after INV001', async () => {
    setKnownKeys('apperror.INV001');
    acceptMyInvite.mockRejectedValue(connectError('INV001'));
    const { accept, acceptError, accepting } = useMyInvites();
    await accept(invite.id);
    expect(acceptError.value?.message).toBe('apperror.INV001');
    expect(listMyInvites).toHaveBeenCalledTimes(1);
    expect(navigateTo).not.toHaveBeenCalled();
    expect(accepting.value).toBe('');
  });

  it('falls back to the accept message for an unknown failure', async () => {
    acceptMyInvite.mockRejectedValue(new Error('down'));
    const { accept, acceptError } = useMyInvites();
    await accept(invite.id);
    expect(acceptError.value?.message).toBe('error.accept_invite');
  });

  it('keeps the list after another refusal', async () => {
    setKnownKeys('apperror.INV002');
    acceptMyInvite.mockRejectedValue(connectError('INV002'));
    const { accept, acceptError } = useMyInvites();
    await accept(invite.id);
    expect(acceptError.value?.message).toBe('apperror.INV002');
    expect(listMyInvites).not.toHaveBeenCalled();
  });

  it('labels built-in and custom roles', () => {
    const { roleLabel } = useMyInvites();
    expect(roleLabel({ ...invite, role: 'owner' } as never)).toBe('members.role_owner');
    expect(roleLabel({ ...invite, role: 'custom', roleName: 'Support' } as never)).toBe('Support');
    expect(roleLabel({ ...invite, role: 'custom', roleName: '' } as never)).toBe('members.role_custom');
    expect(roleLabel({ ...invite, role: 'viewer' } as never)).toBe('viewer');
  });
});
