<script setup lang="ts">
import EmptyState from '#base/components/ui/EmptyState.vue';
import LoadError from '#base/components/ui/LoadError.vue';
import PageHeader from '#base/components/ui/PageHeader.vue';
import ActivityList from '~/components/activity/ActivityList.vue';
import { useActivityRows } from '~/components/activity/useActivityRows';
import { useCan } from '~/composables/useCan';
import { useActivityStore } from '~/stores/activity';
import { useAuthStore } from '~/stores/auth';
import { useOrgsStore } from '~/stores/orgs';

const route = useRoute();
const { t } = useI18n();
const orgs = useOrgsStore();
await orgs.ensureLoaded();
await useAuthStore().load();
const org = computed(() => orgs.bySlug(route.params.org as string));
const canView = useCan('member:write');
const activity = useActivityStore();
if (org.value && canView.value) {
  void activity.load(org.value.id);
}

const rows = useActivityRows(computed(() => activity.items), org.value ? { [org.value.id]: org.value.name } : {});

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
