// @vitest-environment happy-dom
import { create } from '@bufbuild/protobuf';
import { flushPromises } from '@vue/test-utils';
import { createPinia, setActivePinia } from 'pinia';
import { beforeEach, describe, expect, it, vi } from 'vitest';

import { WhoamiResponseSchema } from '#gen/auth/v1/auth_pb';
import { mountPage } from '#test/mount-page';
import { connectError, navigateTo, setClient, setKnownKeys, setRoute } from '#test/nuxt-globals';
import Onboarding from '~/pages/onboarding.vue';
import { useOrgsStore } from '~/stores/orgs';

const invite = { id: 'YeDxg2kMYznPJJG3wVmjj', orgId: 'V3StGXR8Z5jdHj6BmyT2a', orgName: 'Acme', role: 'member', roleName: '', inviterName: 'Ivan', expiresAt: undefined };

function useAuth(opts: { orgCreation: boolean, invites?: unknown[], listMyInvites?: ReturnType<typeof vi.fn>, acceptMyInvite?: ReturnType<typeof vi.fn> }) {
  const listMyInvites = opts.listMyInvites ?? vi.fn().mockResolvedValue({ invites: opts.invites ?? [] });
  const acceptMyInvite = opts.acceptMyInvite ?? vi.fn().mockRejectedValue(new Error('stop'));
  setClient('$authClient', {
    whoami: vi.fn().mockResolvedValue(create(WhoamiResponseSchema, { orgCreation: opts.orgCreation, pendingInviteCount: opts.invites?.length ?? 0, permissions: [] })),
    listMyInvites,
    acceptMyInvite,
  });
  return { listMyInvites, acceptMyInvite };
}

beforeEach(() => {
  setActivePinia(createPinia());
  setRoute({ path: '/onboarding' });
  navigateTo.mockClear();
  useAuth({ orgCreation: true });
});

describe('onboarding', () => {
  it('is one bordered box with the design title and the org fields, not a daisyUI card', async () => {
    useOrgsStore().loaded = true;
    const w = await mountPage(Onboarding);
    expect(w.find('.card').exists()).toBe(false);
    expect(w.get('h1').classes()).toEqual(['text-xl', 'font-semibold']);
    expect(w.get('form').classes()).toEqual(expect.arrayContaining(['rounded-box', 'border', 'border-base-300']));
    expect(w.findAll('form input').length).toBe(2);
  });

  it('shows a load error with Retry when organizations cannot be read', async () => {
    const orgs = useOrgsStore();
    orgs.loaded = true;
    orgs.error = { message: 'down' } as never;
    const load = vi.spyOn(orgs, 'load').mockResolvedValue(undefined as never);
    const w = await mountPage(Onboarding);
    expect(w.find('form').exists()).toBe(false);
    await w.findAll('button').find(b => b.text() === 'common.retry')!.trigger('click');
    await flushPromises();
    expect(load).toHaveBeenCalled();
  });

  it('lists invites above the create form', async () => {
    useAuth({ orgCreation: true, invites: [invite] });
    useOrgsStore().loaded = true;
    const w = await mountPage(Onboarding);
    expect(w.findAll('h1').length).toBe(1);
    expect(w.get('section h1').text()).toBe('onboarding.invites_title');
    expect(w.get('form h2').text()).toBe('onboarding.create_instead');
    expect(w.find('form h1').exists()).toBe(false);
    expect(w.findAll('form input').length).toBe(2);
  });

  it('hides the create form when org creation is off', async () => {
    const { acceptMyInvite } = useAuth({ orgCreation: false, invites: [invite] });
    useOrgsStore().loaded = true;
    const w = await mountPage(Onboarding);
    expect(w.find('form').exists()).toBe(false);
    const accept = w.get('section button');
    expect(accept.attributes('disabled')).toBeUndefined();
    await accept.trigger('click');
    await flushPromises();
    expect(acceptMyInvite).toHaveBeenCalledWith({ inviteId: invite.id });
  });

  it('goes to the org list with no invites and no org creation', async () => {
    useAuth({ orgCreation: false });
    useOrgsStore().loaded = true;
    await mountPage(Onboarding);
    expect(navigateTo).toHaveBeenCalledWith('/orgs', { replace: true });
  });

  it('keeps the plain create form with no invites', async () => {
    useOrgsStore().loaded = true;
    const w = await mountPage(Onboarding);
    expect(w.get('h1').text()).toBe('onboarding.title');
    expect(w.find('section').exists()).toBe(false);
  });

  it('shows an invites load error with Retry', async () => {
    const listMyInvites = vi.fn().mockRejectedValue(new Error('down'));
    useAuth({ orgCreation: true, listMyInvites });
    useOrgsStore().loaded = true;
    const w = await mountPage(Onboarding);
    expect(listMyInvites).toHaveBeenCalledTimes(1);
    await w.findAll('button').find(b => b.text() === 'common.retry')!.trigger('click');
    await flushPromises();
    expect(listMyInvites).toHaveBeenCalledTimes(2);
  });

  describe('accept of a dead invite', () => {
    async function acceptDead(orgCreation: boolean) {
      setKnownKeys('apperror.INV001');
      const listMyInvites = vi.fn().mockResolvedValueOnce({ invites: [invite] }).mockResolvedValue({ invites: [] });
      useAuth({ orgCreation, listMyInvites, acceptMyInvite: vi.fn().mockRejectedValue(connectError('INV001')) });
      useOrgsStore().loaded = true;
      const w = await mountPage(Onboarding);
      navigateTo.mockClear();
      await w.get('section button').trigger('click');
      await flushPromises();
      return w;
    }

    it('accept of a dead invite leaves onboarding when nothing remains and org creation is off', async () => {
      await acceptDead(false);
      expect(navigateTo).toHaveBeenCalledWith('/orgs', { replace: true });
    });

    it('accept of a dead invite keeps the create form and shows the error when org creation is on', async () => {
      const w = await acceptDead(true);
      expect(navigateTo).not.toHaveBeenCalled();
      expect(w.find('form').exists()).toBe(true);
      expect(w.text()).toContain('apperror.INV001');
    });
  });
});
