import type { ShownError } from '#base/lib/apperror/message';
import type { AuditEvent as AuditEventPB } from '#gen/org/v1/org_pb';
import { timestampDate } from '@bufbuild/protobuf/wkt';
import { useErrorMessage } from '#base/composables/useErrorMessage';

export interface ActivityEvent {
  id: string;
  occurredAt?: Date;
  actorKind: string;
  actorId: string;
  actorEmail: string;
  action: string;
  targetKind: string;
  targetId: string;
  reason: string;
  detail: Record<string, string>;
}

const pageSize = 50;

// toEvent maps an audit event to the plain shape the activity pages show.
export function toEvent(e: AuditEventPB): ActivityEvent {
  return {
    id: e.id,
    occurredAt: e.occurredAt ? timestampDate(e.occurredAt) : undefined,
    actorKind: e.actorKind,
    actorId: e.actorId,
    actorEmail: e.actorEmail,
    action: e.action,
    targetKind: e.targetKind,
    targetId: e.targetId,
    reason: e.reason,
    detail: { ...e.detail },
  };
}

// useActivityStore pages an organization's audit events, newest first, 50 at a time.
export const useActivityStore = defineStore('activity', () => {
  const { $orgClient: client } = useNuxtApp();
  const errorMessage = useErrorMessage();
  const orgId = ref('');
  const items = ref<ActivityEvent[]>([]);
  const nextPageToken = ref('');
  const loading = ref(false);
  const error = ref<ShownError | null>(null);
  const moreError = ref<ShownError | null>(null);
  let latest = 0;

  async function fetch(pageToken = '') {
    const mine = ++latest;
    loading.value = true;
    error.value = null;
    moreError.value = null;
    try {
      const res = await client.listOrgActivity({ orgId: orgId.value, pageSize, ...(pageToken ? { pageToken } : {}) });
      if (mine === latest) {
        const page = res.events.map(toEvent);
        items.value = pageToken ? [...items.value, ...page] : page;
        nextPageToken.value = res.nextPageToken;
      }
    } catch (e) {
      if (mine === latest && pageToken) {
        moreError.value = errorMessage(e, 'error.load_activity');
      } else if (mine === latest) {
        items.value = [];
        error.value = errorMessage(e, 'error.load_activity');
      }
    } finally {
      if (mine === latest) {
        loading.value = false;
      }
    }
  }

  function load(org: string) {
    if (org !== orgId.value) {
      items.value = [];
      nextPageToken.value = '';
    }
    orgId.value = org;
    return fetch();
  }

  function loadMore() {
    return nextPageToken.value ? fetch(nextPageToken.value) : Promise.resolve();
  }

  return { orgId, items, nextPageToken, loading, error, moreError, load, loadMore };
});
