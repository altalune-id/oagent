<script setup lang="ts">
import type { Column } from '#base/components/ui/types';
import type { AdminOrg } from '~/stores/admin';
import DataTable from '#base/components/ui/DataTable.vue';
import LoadError from '#base/components/ui/LoadError.vue';
import PageHeader from '#base/components/ui/PageHeader.vue';
import SystemBadge from '#base/components/ui/SystemBadge.vue';
import { useDates } from '#base/composables/useDates';
import { useAdminStore } from '~/stores/admin';

const { t } = useI18n();
const { moment } = useDates('—');
const admin = useAdminStore();
void admin.loadOrgs();

const columns = computed<Column[]>(() => [
  { key: 'name', label: t('common.name') },
  { key: 'id', label: t('common.id'), mono: true },
  { key: 'plan', label: t('admin.col_plan') },
  { key: 'memberCount', label: t('admin.col_members'), align: 'end' },
  { key: 'projectCount', label: t('admin.col_projects'), align: 'end' },
  { key: 'lastActiveAt', label: t('admin.col_last_active'), muted: true },
]);

useHead({ title: () => `${t('admin.orgs_title')} · OAgent` });
</script>

<template>
  <div class="flex flex-col gap-4">
    <PageHeader :title="t('admin.orgs_title')" :description="t('admin.orgs_subtitle')" />
    <LoadError v-if="admin.errors.orgs" :error="admin.errors.orgs" :busy="admin.loading.orgs" :retry-label="t('common.retry')" @retry="admin.loadOrgs()" />
    <DataTable v-else :columns="columns" :rows="admin.orgs" row-key="id" :caption="t('admin.orgs_title')" :loading="admin.loading.orgs && !admin.orgs.length" stacked>
      <template #cell-name="{ row }: { row: AdminOrg }">
        <span class="inline-flex items-center gap-2">
          <NuxtLink :to="`/admin/orgs/${row.slug}`" class="link link-hover font-medium">{{ row.name }}</NuxtLink>
          <SystemBadge v-if="row.isSystem" :label="t('admin.system')" />
        </span>
      </template>
      <template #cell-lastActiveAt="{ row }: { row: AdminOrg }">
        <span class="whitespace-nowrap">{{ moment(row.lastActiveAt) }}</span>
      </template>
    </DataTable>
  </div>
</template>
