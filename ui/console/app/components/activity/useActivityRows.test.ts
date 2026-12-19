import { describe, expect, it } from 'vitest';
import { ref } from 'vue';
import { setKnownKeys } from '#test/nuxt-globals';
import { useActivityRows } from './useActivityRows';

const at = new Date('2026-12-01T10:00:00Z');
const base = { id: 'e1', occurredAt: at, actorKind: 'user', actorId: 'Us', actorEmail: 'ann@example.com', action: 'member.role_changed', targetKind: 'user', targetId: 'Ub', reason: '', detail: {} as Record<string, string> };

describe('useActivityRows', () => {
  it('names actors, actions and targets the same way on every activity page', () => {
    setKnownKeys('activity.action_member_role_changed', 'activity.action_limit_set');
    const events = ref([
      { ...base, reason: 'promotion', detail: { email: 'budi@example.com' } },
      { ...base, id: 'e2', actorKind: 'api_key', actorId: 'k9Zq', action: 'apikey.revoked', targetKind: 'api_key', targetId: 'a1B2' },
      { ...base, id: 'e3', actorKind: 'system', action: 'org.updated', targetKind: 'org', targetId: 'Or', detail: { name: 'Acme' } },
      { ...base, id: 'e4', actorEmail: '', actorId: 'Us9', action: 'limit.set', targetKind: 'org', targetId: 'Or', detail: { key: 'org.projects', from: '4', value: '-1' } },
      { ...base, id: 'e5', action: 'user.suspended', targetKind: 'user', targetId: 'Ub' },
    ]);
    const rows = useActivityRows(events);
    expect(rows.value.map(r => [r.actor, r.action, r.target, r.reason])).toEqual([
      ['ann@example.com', 'activity.action_member_role_changed', 'budi@example.com', 'promotion'],
      ['activity.actor_api_key|{"hint":"k9Zq"}', 'apikey.revoked', 'activity.target_api_key|{"hint":"a1B2"}', ''],
      ['activity.actor_system', 'org.updated', 'Acme', ''],
      ['Us9', 'activity.action_limit_set', 'Or · org.projects: 4 → limits.unlimited', ''],
      ['ann@example.com', 'user.suspended', 'Ub', ''],
    ]);
    expect(rows.value[0]!.when).toContain('2026');
  });

  it('names an org by its name when the page knows it, so a support visit reads as the org', () => {
    const events = ref([{ ...base, action: 'support.entered', targetKind: 'org', targetId: 'Or4', reason: 'ticket' }]);
    expect(useActivityRows(events, { Or4: 'Acme Corp' }).value[0]!.target).toBe('Acme Corp');
    expect(useActivityRows(events).value[0]!.target).toBe('Or4');
  });

  it('names the org of a limit change by its name when the page knows it', () => {
    const events = ref([{ ...base, action: 'limit.set', targetKind: 'org', targetId: 'Or4', detail: { key: 'org.members', from: '5', value: '9' } }]);
    expect(useActivityRows(events, { Or4: 'Acme Corp' }).value[0]!.target).toBe('Acme Corp · org.members: 5 → 9');
  });
});
