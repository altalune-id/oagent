// @vitest-environment happy-dom
import { create } from '@bufbuild/protobuf';
import { timestampFromDate } from '@bufbuild/protobuf/wkt';
import { flushPromises, mount } from '@vue/test-utils';
import { createPinia, setActivePinia } from 'pinia';
import { beforeEach, describe, expect, it, vi } from 'vitest';
import { defineComponent, h } from 'vue';

import { WhoamiResponseSchema } from '#gen/auth/v1/auth_pb';
import { AuditEventSchema } from '#gen/org/v1/org_pb';
import { mountPage } from '#test/mount-page';
import { setClient, setKnownKeys, setRoute } from '#test/nuxt-globals';
import { useOrgNav } from '~/components/layout/useOrgNav';
import Activity from '~/pages/o/[org]/settings/activity.vue';
import { useAuthStore } from '~/stores/auth';
import { useOrgsStore } from '~/stores/orgs';

const orgId = 'B6rTn1YkM8wQz3XpL5vGd';
const at = new Date('2026-12-01T10:00:00Z');
const roleChange = create(AuditEventSchema, {
  id: 'Ev1tR7wQ2xKp9VbNc3HzL',
  occurredAt: timestampFromDate(at),
  actorKind: 'user',
  actorId: 'FtGrdYskgDVDf8apKsMdn',
  actorEmail: 'ann@example.com',
  action: 'member.role_changed',
  targetKind: 'user',
  targetId: 'Ub4tR7wQ2xKp9VbNc3HzL',
  reason: 'promotion',
  detail: { from_role: 'member', to_role: 'admin' },
});
const keyRevoked = create(AuditEventSchema, {
  id: 'Ev2tR7wQ2xKp9VbNc3HzL',
  occurredAt: timestampFromDate(at),
  actorKind: 'api_key',
  actorId: 'k9Zq',
  action: 'apikey.revoked',
  targetKind: 'api_key',
  targetId: 'a1B2',
  detail: { name: 'deploy', kind: 'org' },
});

function whoami(permissions: string[]) {
  setClient('$authClient', { whoami: vi.fn().mockResolvedValue(create(WhoamiResponseSchema, { userId: 'FtGrdYskgDVDf8apKsMdn', permissions })) });
}

beforeEach(() => {
  setActivePinia(createPinia());
  useOrgsStore().items = [{ id: orgId, slug: 'acme', name: 'Acme', role: 'owner', permissions: [] }];
  useOrgsStore().loaded = true;
  setRoute({ path: '/o/acme/settings/activity', params: { org: 'acme' } });
  setKnownKeys('activity.action_member_role_changed');
  whoami(['member:read', 'member:write']);
});

describe('activity page', () => {
  it('names a support visit by the org, not its id', async () => {
    const visit = create(AuditEventSchema, { id: 'Ev3tR7wQ2xKp9VbNc3HzL', occurredAt: timestampFromDate(at), actorKind: 'staff', actorEmail: 'staff@example.com', action: 'support.entered', targetKind: 'org', targetId: orgId, reason: 'ticket 42' });
    setClient('$orgClient', { listOrgActivity: vi.fn().mockResolvedValue({ events: [visit], nextPageToken: '' }) });
    const w = await mountPage(Activity);
    await flushPromises();
    expect(w.findAll('tbody td').map(td => td.text())).toContain('Acme');
    expect(w.findAll('tbody td').map(td => td.text())).not.toContain(orgId);
  });

  it('lists actor, action, target, reason and time, and loads more', async () => {
    const listOrgActivity = vi.fn()
      .mockResolvedValueOnce({ events: [roleChange], nextPageToken: 'p2' })
      .mockResolvedValueOnce({ events: [keyRevoked], nextPageToken: '' });
    setClient('$orgClient', { listOrgActivity });
    const w = await mountPage(Activity);
    await flushPromises();
    expect(w.get('h1').text()).toBe('activity.title');
    expect(listOrgActivity).toHaveBeenLastCalledWith({ orgId, pageSize: 50 });
    const text = w.text();
    expect(text).toContain('ann@example.com');
    expect(text).toContain('activity.action_member_role_changed');
    expect(text).toContain('Ub4tR7wQ2xKp9VbNc3HzL');
    expect(text).toContain('promotion');
    expect(text).toContain('2026');

    const more = w.findAll('button').find(b => b.text().includes('activity.load_more'))!;
    await more.trigger('click');
    await flushPromises();
    expect(listOrgActivity).toHaveBeenLastCalledWith({ orgId, pageSize: 50, pageToken: 'p2' });
    expect(w.text()).toContain('apikey.revoked');
    expect(w.text()).toContain('activity.actor_api_key');
    expect(w.findAll('button').some(b => b.text().includes('activity.load_more'))).toBe(false);
  });

  it('names orgs and keys as people read them, and hides Reason when no row has one', async () => {
    const renamed = create(AuditEventSchema, {
      id: 'Ev3tR7wQ2xKp9VbNc3HzL',
      occurredAt: timestampFromDate(at),
      actorKind: 'user',
      actorEmail: 'ann@example.com',
      action: 'org.updated',
      targetKind: 'org',
      targetId: orgId,
      detail: { name: 'Acme Two', from_name: 'Acme', to_name: 'Acme Two' },
    });
    setClient('$orgClient', { listOrgActivity: vi.fn().mockResolvedValue({ events: [renamed, keyRevoked], nextPageToken: '' }) });
    const w = await mountPage(Activity);
    await flushPromises();
    const cells = w.findAll('td').map(td => td.text());
    expect(cells).toContain('Acme Two');
    expect(cells.some(c => c.startsWith('activity.target_api_key'))).toBe(true);
    expect(w.text()).not.toContain('activity.col_reason');
    const when = w.findAll('td').find(td => td.text().includes('2026'))!;
    expect(when.find('.whitespace-nowrap').exists()).toBe(true);
    expect(w.find('td .break-all').exists()).toBe(true);
  });

  it('shows Reason when a row has one', async () => {
    setClient('$orgClient', { listOrgActivity: vi.fn().mockResolvedValue({ events: [roleChange], nextPageToken: '' }) });
    const w = await mountPage(Activity);
    await flushPromises();
    expect(w.text()).toContain('activity.col_reason');
  });

  it('shows a failed next page next to the button and keeps the rows', async () => {
    const listOrgActivity = vi.fn()
      .mockResolvedValueOnce({ events: [roleChange], nextPageToken: 'p2' })
      .mockRejectedValueOnce(new Error('offline'));
    setClient('$orgClient', { listOrgActivity });
    const w = await mountPage(Activity);
    await flushPromises();
    await w.findAll('button').find(b => b.text().includes('activity.load_more'))!.trigger('click');
    await flushPromises();
    expect(w.text()).toContain('ann@example.com');
    expect(w.get('[data-testid="activity-more-error"]').text()).toContain('error.load_activity');
    expect(w.findAll('button').some(b => b.text().includes('activity.load_more'))).toBe(true);
  });

  it('shows the empty state when nothing happened yet', async () => {
    setClient('$orgClient', { listOrgActivity: vi.fn().mockResolvedValue({ events: [], nextPageToken: '' }) });
    const w = await mountPage(Activity);
    await flushPromises();
    expect(w.text()).toContain('activity.empty');
  });

  it('offers Retry when the activity fails to load', async () => {
    const listOrgActivity = vi.fn().mockRejectedValueOnce(new Error('offline')).mockResolvedValue({ events: [roleChange], nextPageToken: '' });
    setClient('$orgClient', { listOrgActivity });
    const w = await mountPage(Activity);
    await flushPromises();
    await w.findAll('button').find(b => b.text().includes('common.retry'))!.trigger('click');
    await flushPromises();
    expect(listOrgActivity).toHaveBeenCalledTimes(2);
    expect(w.text()).toContain('ann@example.com');
  });

  it('reads nothing without member:write', async () => {
    whoami(['member:read']);
    const listOrgActivity = vi.fn();
    setClient('$orgClient', { listOrgActivity });
    const w = await mountPage(Activity);
    await flushPromises();
    expect(listOrgActivity).not.toHaveBeenCalled();
    expect(w.text()).toContain('activity.no_access');
  });
});

describe('org nav', () => {
  const Nav = defineComponent({
    setup() {
      const nav = useOrgNav();
      return () => h('ul', nav.value.items.map(i => h('li', i.key)));
    },
  });

  it('shows Activity only to people with member:write', async () => {
    await useAuthStore().load();
    expect(mount(Nav).text()).toContain('activity');
    setActivePinia(createPinia());
    whoami(['member:read']);
    await useAuthStore().load();
    expect(mount(Nav).text()).not.toContain('activity');
  });
});
