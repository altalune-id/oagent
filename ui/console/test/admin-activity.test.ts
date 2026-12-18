// @vitest-environment happy-dom
import { create } from '@bufbuild/protobuf';
import { timestampFromDate } from '@bufbuild/protobuf/wkt';
import { flushPromises } from '@vue/test-utils';
import { createPinia, setActivePinia } from 'pinia';
import { beforeEach, describe, expect, it, vi } from 'vitest';
import { AuditEventSchema } from '#gen/org/v1/org_pb';
import { mountPage } from '#test/mount-page';
import { setClient, setKnownKeys, setRoute } from '#test/nuxt-globals';
import ActivityList from '~/components/activity/ActivityList.vue';
import Activity from '~/pages/admin/activity.vue';

const at = new Date('2026-12-01T10:00:00Z');
const ev = (id: string, action: string) => create(AuditEventSchema, { id, action, actorKind: 'staff', actorEmail: 'admin@example.com', targetKind: 'user', targetId: 'An6rTn2YkM8wQz3XpN5vG', occurredAt: timestampFromDate(at) });

beforeEach(() => {
  setActivePinia(createPinia());
  setRoute({ path: '/admin/activity' });
  setKnownKeys('activity.action_user_suspended');
});

describe('admin platform activity', () => {
  it('renders the org activity rows and pages with next_page_token', async () => {
    const listPlatformActivity = vi.fn()
      .mockResolvedValueOnce({ events: [ev('e1', 'user.suspended')], nextPageToken: 'p2' })
      .mockResolvedValueOnce({ events: [create(AuditEventSchema, { ...ev('e2', 'limit.set'), targetKind: 'org', targetId: 'Or6rTn2YkM8wQz3XpN5vG', detail: { key: 'org.members', from: '5', value: '9' } })], nextPageToken: '' });
    setClient('$adminClient', { listPlatformActivity, listOrgs: vi.fn().mockResolvedValue({ orgs: [{ id: 'Or6rTn2YkM8wQz3XpN5vG', slug: 'acme', name: 'Acme Corp', plan: 'first', memberCount: 1n, projectCount: 1n }] }) });
    const w = await mountPage(Activity);
    expect(w.get('h1').text()).toBe('admin.activity_title');
    expect(w.findComponent(ActivityList).exists()).toBe(true);
    expect(w.text()).toContain('activity.action_user_suspended');
    expect(w.text()).toContain('admin@example.com');
    await w.findAll('button').find(b => b.text().includes('activity.load_more'))!.trigger('click');
    await flushPromises();
    expect(listPlatformActivity).toHaveBeenLastCalledWith({ pageSize: 50, pageToken: 'p2' });
    expect(w.text()).toContain('limit.set');
    expect(w.text()).toContain('Acme Corp · org.members: 5 → 9');
  });
});
