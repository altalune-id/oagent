<script setup lang="ts">
import type { ActivityRow } from '~/components/activity/ActivityList.vue';
import type { ActivityEvent } from '~/stores/activity';
import EmptyState from '#base/components/ui/EmptyState.vue';
import LoadError from '#base/components/ui/LoadError.vue';
import PageHeader from '#base/components/ui/PageHeader.vue';
import { useDates } from '#base/composables/useDates';
import ActivityList from '~/components/activity/ActivityList.vue';
import { useCan } from '~/composables/useCan';
import { useActivityStore } from '~/stores/activity';
import { useAuthStore } from '~/stores/auth';
import { useOrgsStore } from '~/stores/orgs';

const route = useRoute();
const { t, te } = useI18n();
const { moment } = useDates();
const orgs = useOrgsStore();
await orgs.ensureLoaded();
await useAuthStore().load();
const org = computed(() => orgs.bySlug(route.params.org as string));
const canView = useCan('member:write');
const activity = useActivityStore();
if (org.value && canView.value) {
  void activity.load(org.value.id);
}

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

function target(e: ActivityEvent): string {
  if (e.targetKind === 'api_key') {
    return t('activity.target_api_key', { hint: e.targetId });
  }
  if (e.targetKind === 'org') {
    return e.detail.name || e.targetId;
  }
  return e.detail.email || e.targetId;
}

const rows = computed<ActivityRow[]>(() => activity.items.map(e => ({
  id: e.id,
  when: moment(e.occurredAt),
  actor: actor(e),
  action: action(e.action),
  target: target(e),
  reason: e.reason,
})));

const labels = computed(() => ({
  caption: t('activity.title'),
  when: t('activity.col_when'),
  actor: t('activity.col_actor'),
  action: t('activity.col_action'),
  target: t('activity.col_target'),
  reason: t('activity.col_reason'),
  empty: t('activity.empty'),
  emptyBody: t('activity.empty_body'),
  loadMore: t('activity.load_more'),
}));

useHead({ title: () => `${org.value?.name ?? t('org.title')} · ${t('activity.title')} · OAgent` });
</script>

<template>
  <div v-if="org" class="flex flex-col gap-4">
    <PageHeader :title="t('activity.title')" :description="t('activity.subtitle')" />
    <EmptyState v-if="!canView" icon="lucide:lock" :title="t('activity.no_access')" />
    <LoadError v-else-if="activity.error && activity.items.length === 0" :error="activity.error" :busy="activity.loading" :retry-label="t('common.retry')" @retry="activity.load(org.id)" />
    <ActivityList v-else :rows="rows" :labels="labels" :loading="activity.loading" :more="!!activity.nextPageToken" :more-error="activity.moreError" @load-more="activity.loadMore()" />
  </div>
</template>
