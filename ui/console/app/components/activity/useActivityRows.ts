import type { Ref } from 'vue';
import type { ActivityRow } from '~/components/activity/ActivityList.vue';
import type { ActivityEvent } from '~/stores/activity';
import { unref } from 'vue';
import { useDates } from '#base/composables/useDates';

// useActivityRows turns audit events into the rows every activity page shows, in the browser's timezone.
export function useActivityRows(events: Readonly<Ref<ActivityEvent[]>>, names: Readonly<Ref<Record<string, string>>> | Record<string, string> = {}) {
  const { t, te } = useI18n();
  const { moment } = useDates();

  function actor(e: ActivityEvent): string {
    if (e.actorKind === 'api_key') {
      return t('activity.actor_api_key', { hint: e.actorId });
    }
    if (e.actorKind === 'system') {
      return t('activity.actor_system');
    }
    return e.actorEmail || e.actorId;
  }

  function action(name: string): string {
    const key = `activity.action_${name.replaceAll('.', '_')}`;
    return te(key) ? t(key) : name;
  }

  function value(v?: string): string {
    return v === '-1' ? t('limits.unlimited') : v ?? '';
  }

  function limitTarget(e: ActivityEvent): string {
    return (e.targetKind === 'org' && unref(names)[e.targetId]) || e.targetId;
  }

  function target(e: ActivityEvent): string {
    if (e.targetKind === 'api_key') {
      return t('activity.target_api_key', { hint: e.targetId });
    }
    if (e.action === 'limit.set' && e.detail.from !== undefined) {
      return `${limitTarget(e)} · ${e.detail.key ?? ''}: ${value(e.detail.from)} → ${value(e.detail.value)}`;
    }
    if (e.action.startsWith('limit.')) {
      return `${limitTarget(e)} · ${e.detail.key ?? ''}`;
    }
    if (e.targetKind === 'org') {
      return e.detail.name || unref(names)[e.targetId] || e.targetId;
    }
    return e.detail.email || e.targetId;
  }

  return computed<ActivityRow[]>(() => events.value.map(e => ({
    id: e.id,
    when: moment(e.occurredAt),
    actor: actor(e),
    action: action(e.action),
    target: target(e),
    reason: e.reason,
  })));
}
