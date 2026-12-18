<script setup lang="ts">
import LoadError from '#base/components/ui/LoadError.vue';
import PageHeader from '#base/components/ui/PageHeader.vue';
import ActivityList from '~/components/activity/ActivityList.vue';
import { useActivityRows } from '~/components/activity/useActivityRows';
import { useAdminStore } from '~/stores/admin';

const { t } = useI18n();
const admin = useAdminStore();
void admin.loadActivity();
void admin.ensureOrgs();
const rows = useActivityRows(computed(() => admin.activity), computed(() => Object.fromEntries(admin.orgs.map(o => [o.id, o.name]))));

const labels = computed(() => ({
  caption: t('admin.activity_title'),
  when: t('activity.col_when'),
  actor: t('activity.col_actor'),
  action: t('activity.col_action'),
  target: t('activity.col_target'),
  reason: t('activity.col_reason'),
  empty: t('activity.empty'),
  emptyBody: t('admin.activity_empty_body'),
  loadMore: t('activity.load_more'),
}));

useHead({ title: () => `${t('admin.activity_title')} · OAgent` });
</script>

<template>
  <div class="flex flex-col gap-4">
    <PageHeader :title="t('admin.activity_title')" :description="t('admin.activity_subtitle')" />
    <LoadError v-if="admin.errors.activity && !admin.activity.length" :error="admin.errors.activity" :busy="admin.loading.activity" :retry-label="t('common.retry')" @retry="admin.loadActivity()" />
    <ActivityList v-else :rows="rows" :labels="labels" :loading="admin.loading.activity" :more="!!admin.nextPageToken" :more-error="admin.moreError" @load-more="admin.loadMoreActivity()" />
  </div>
</template>
