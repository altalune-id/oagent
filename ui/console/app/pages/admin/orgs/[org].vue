<script setup lang="ts">
import type { Column, KeyValueItem } from '#base/components/ui/types';
import type { AdminProject } from '~/stores/admin';
import AppButton from '#base/components/ui/AppButton.vue';
import DataTable from '#base/components/ui/DataTable.vue';
import EmptyState from '#base/components/ui/EmptyState.vue';
import KeyValue from '#base/components/ui/KeyValue.vue';
import LoadError from '#base/components/ui/LoadError.vue';
import PageHeader from '#base/components/ui/PageHeader.vue';
import Section from '#base/components/ui/Section.vue';
import { useDates } from '#base/composables/useDates';
import AssumeModal from '~/components/support/AssumeModal.vue';
import { useSupportStart } from '~/components/support/useSupportStart';
import { useAdminStore } from '~/stores/admin';

const route = useRoute();
const { t } = useI18n();
const { moment } = useDates('—');
const admin = useAdminStore();
await admin.ensureOrgs();
const org = computed(() => admin.orgBySlug(route.params.org as string));
if (org.value) {
  void admin.loadOrg(org.value.id);
}

const start = useSupportStart(org.value?.id ?? '');
const { open, reason, busy, error, errors } = start;

const details = computed<KeyValueItem[]>(() => org.value
  ? [
      { label: t('common.id'), value: org.value.id, mono: true, copy: true },
      { label: t('admin.col_plan'), value: org.value.plan },
      { label: t('admin.owners'), value: admin.detail?.owners.join(', ') || '—' },
      { label: t('admin.col_members'), value: String(org.value.memberCount) },
      { label: t('admin.col_projects'), value: String(org.value.projectCount) },
      { label: t('admin.col_last_active'), value: moment(org.value.lastActiveAt) },
      { label: t('admin.col_created'), value: moment(org.value.createdAt) },
    ]
  : []);

const columns = computed<Column[]>(() => [
  { key: 'name', label: t('common.name') },
  { key: 'id', label: t('common.id'), mono: true },
  { key: 'createdAt', label: t('admin.col_created'), muted: true },
]);

const assumeLabels = computed(() => ({
  title: t('support.assume_title', { org: org.value?.name ?? '' }),
  body: t('support.assume_body'),
  reason: t('support.reason'),
  required: t('support.required'),
  cancel: t('common.cancel'),
  submit: t('support.enter'),
}));

useHead({ title: () => `${org.value?.name ?? t('admin.orgs_title')} · OAgent` });
</script>

<template>
  <LoadError v-if="admin.errors.orgs" :error="admin.errors.orgs" :busy="admin.loading.orgs" :retry-label="t('common.retry')" @retry="admin.loadOrgs()" />
  <EmptyState v-else-if="!org" icon="lucide:building-2" :title="t('admin.org_not_found')" :heading-level="1">
    <template #actions>
      <AppButton variant="outline" size="sm" to="/admin/orgs">
        {{ t('admin.orgs_title') }}
      </AppButton>
    </template>
  </EmptyState>
  <div v-else class="flex flex-col gap-4">
    <PageHeader :title="org.name">
      <template v-if="!org.isSystem" #actions>
        <AppButton size="sm" @click="start.show()">
          <Icon name="lucide:log-in" size="16" class="shrink-0" aria-hidden="true" />
          {{ t('support.assume') }}
        </AppButton>
      </template>
    </PageHeader>
    <Section :title="t('admin.org_details')" flush>
      <KeyValue :items="details" :copy-label="t('common.copy_label', { label: '{label}' })" />
    </Section>
    <section class="flex flex-col gap-2">
      <h2 class="text-ui font-semibold">
        {{ t('admin.col_projects') }}
      </h2>
      <LoadError v-if="admin.errors.org" :error="admin.errors.org" :busy="admin.loading.org" :retry-label="t('common.retry')" @retry="admin.loadOrg(org.id)" />
      <DataTable v-else :columns="columns" :rows="admin.detail?.projects ?? []" row-key="id" :caption="t('admin.col_projects')" :loading="admin.loading.org" stacked>
        <template #cell-createdAt="{ row }: { row: AdminProject }">
          {{ moment(row.createdAt) }}
        </template>
        <template #empty>
          <EmptyState icon="lucide:folders" :title="t('admin.no_projects')" />
        </template>
      </DataTable>
    </section>
    <AssumeModal
      v-model:reason="reason"
      :open="open"
      :busy="busy"
      :error="error"
      :reason-error="errors.reason"
      :labels="assumeLabels"
      @submit="start.submit()"
      @close="start.hide()"
    />
  </div>
</template>
