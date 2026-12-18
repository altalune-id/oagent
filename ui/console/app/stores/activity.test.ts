import { create } from '@bufbuild/protobuf';
import { timestampFromDate } from '@bufbuild/protobuf/wkt';
import { createPinia, setActivePinia } from 'pinia';
import { beforeEach, describe, expect, it, vi } from 'vitest';
import { AuditEventSchema } from '#gen/org/v1/org_pb';
import { connectError, deferred, setClient } from '#test/nuxt-globals';
import { useActivityStore } from './activity';

const orgId = 'Or4tR7wQ2xKp9VbNc3HzL';
const otherOrg = 'Ot4tR7wQ2xKp9VbNc3HzL';
const at = new Date('2026-12-01T10:00:00Z');
function event(id: string, action = 'member.role_changed') {
  return create(AuditEventSchema, {
    id,
    occurredAt: timestampFromDate(at),
    actorKind: 'user',
    actorId: 'Us4tR7wQ2xKp9VbNc3HzL',
    actorEmail: 'ada@example.com',
    action,
    targetKind: 'user',
    targetId: 'Ub4tR7wQ2xKp9VbNc3HzL',
    reason: '',
    detail: { from_role: 'member', to_role: 'admin' },
  });
}

function client(over: Record<string, ReturnType<typeof vi.fn>> = {}) {
  const c = {
    listOrgActivity: vi.fn().mockResolvedValue({ events: [event('e1')], nextPageToken: 'p2' }),
    ...over,
  };
  setClient('$orgClient', c);
  return c;
}

describe('useActivityStore', () => {
  beforeEach(() => {
    setActivePinia(createPinia());
  });

  it('maps events and pages on request', async () => {
    const c = client();
    const store = useActivityStore();
    await store.load(orgId);
    expect(c.listOrgActivity).toHaveBeenLastCalledWith({ orgId, pageSize: 50 });
    expect(store.items).toEqual([{
      id: 'e1',
      occurredAt: at,
      actorKind: 'user',
      actorId: 'Us4tR7wQ2xKp9VbNc3HzL',
      actorEmail: 'ada@example.com',
      action: 'member.role_changed',
      targetKind: 'user',
      targetId: 'Ub4tR7wQ2xKp9VbNc3HzL',
      reason: '',
      detail: { from_role: 'member', to_role: 'admin' },
    }]);
    expect(store.nextPageToken).toBe('p2');

    c.listOrgActivity.mockResolvedValueOnce({ events: [event('e2', 'apikey.created')], nextPageToken: '' });
    await store.loadMore();
    expect(c.listOrgActivity).toHaveBeenLastCalledWith({ orgId, pageSize: 50, pageToken: 'p2' });
    expect(store.items.map(e => e.id)).toEqual(['e1', 'e2']);
    expect(store.nextPageToken).toBe('');
    await store.loadMore();
    expect(c.listOrgActivity).toHaveBeenCalledTimes(2);
  });

  it('drops a stale answer when the org changes mid-load', async () => {
    const slow = deferred<unknown>();
    const c = client();
    c.listOrgActivity.mockReturnValueOnce(slow.promise);
    const store = useActivityStore();
    const first = store.load(orgId);
    await store.load(otherOrg);
    slow.resolve({ events: [event('stale')], nextPageToken: 'x' });
    await first;
    expect(store.items.map(e => e.id)).toEqual(['e1']);
    expect(store.loading).toBe(false);
  });

  it('clears the list as soon as the org changes', async () => {
    const slow = deferred<unknown>();
    const c = client();
    const store = useActivityStore();
    await store.load(orgId);
    expect(store.items).toHaveLength(1);
    c.listOrgActivity.mockReturnValueOnce(slow.promise);
    const next = store.load(otherOrg);
    expect(store.items).toEqual([]);
    expect(store.nextPageToken).toBe('');
    slow.resolve({ events: [], nextPageToken: '' });
    await next;
  });

  it('keeps the list and reports a failed next page apart from a failed load', async () => {
    const c = client();
    const store = useActivityStore();
    await store.load(orgId);
    c.listOrgActivity.mockRejectedValueOnce(connectError('GEN900'));
    await store.loadMore();
    expect(store.items.map(e => e.id)).toEqual(['e1']);
    expect(store.error).toBeNull();
    expect(store.moreError).not.toBeNull();
    expect(store.nextPageToken).toBe('p2');
    await store.loadMore();
    expect(store.moreError).toBeNull();
  });

  it('shows a load error and keeps nothing', async () => {
    client({ listOrgActivity: vi.fn().mockRejectedValue(connectError('GEN007')) });
    const store = useActivityStore();
    await store.load(orgId);
    expect(store.items).toEqual([]);
    expect(store.error).not.toBeNull();
    expect(store.loading).toBe(false);
  });
});
