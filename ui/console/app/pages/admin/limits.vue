<script setup lang="ts">
import type { Column } from '#base/components/ui/types';
import type { LimitOverride, LimitRow } from '~/stores/admin';
import AppButton from '#base/components/ui/AppButton.vue';
import ConfirmModal from '#base/components/ui/ConfirmModal.vue';
import DataTable from '#base/components/ui/DataTable.vue';
import EmptyState from '#base/components/ui/EmptyState.vue';
import LoadError from '#base/components/ui/LoadError.vue';
import PageHeader from '#base/components/ui/PageHeader.vue';
import { useConfirm } from '#base/composables/useConfirm';
import LimitEditModal from '~/components/admin/LimitEditModal.vue';
import { useLimitEdit, useLimitKeyLabel } from '~/components/admin/useLimitEdit';
import { useAdminStore } from '~/stores/admin';

const { t } = useI18n();
const admin = useAdminStore();
await Promise.all([admin.ensureOrgs(), admin.loadUsers()]);

const inUse = computed(() => [...new Set(admin.orgs.map(o => o.plan).filter(Boolean))].sort());
const plans = computed(() => (admin.plans.length ? admin.plans : inUse.value));
const plan = ref(inUse.value[0] ?? '');
watch(plan, p => admin.loadLimits(p), { immediate: true });

const edit = useLimitEdit(plan);
const clear = useConfirm<LimitOverride>(o => edit.clear(o), 'error.admin_set_limit');

function shown(v?: number): string {
  if (v === undefined) {
    return '—';
  }
  return v === -1 ? t('limits.unlimited') : String(v);
}

const keyLabel = useLimitKeyLabel();
const overrideRows = computed(() => admin.overrides.map(o => ({ ...o, rowKey: `${o.subjectKind}:${o.subjectId}:${o.key}` })));

const planColumns = computed<Column[]>(() => [
  { key: 'key', label: t('limits.col_key') },
  { key: 'subjectKind', label: t('limits.col_applies_to'), muted: true },
  { key: 'defaultValue', label: t('limits.col_default'), align: 'end' },
  { key: 'planValue', label: t('limits.col_plan'), align: 'end' },
  { key: 'effective', label: t('limits.col_effective'), align: 'end' },
  { key: 'actions', label: t('admin.col_actions'), hideLabel: true, align: 'end' },
]);

const overrideColumns = computed<Column[]>(() => [
  { key: 'subjectName', label: t('limits.col_subject') },
  { key: 'key', label: t('limits.col_key') },
  { key: 'value', label: t('limits.value'), align: 'end' },
  { key: 'actions', label: t('admin.col_actions'), hideLabel: true, align: 'end' },
]);

useHead({ title: () => `${t('admin.limits_title')} · OAgent` });
</script>

<template>
  <div class="flex flex-col gap-4">
    <PageHeader :title="t('admin.limits_title')" :description="t('admin.limits_subtitle')">
      <template #actions>
        <label class="flex items-center gap-2 text-ui">
          {{ t('admin.col_plan') }}
          <select v-model="plan" class="select select-sm w-40 text-ui" data-testid="plan">
            <option v-for="p in plans" :key="p" :value="p">{{ p }}</option>
          </select>
        </label>
      </template>
    </PageHeader>
    <LoadError v-if="admin.errors.limits" :error="admin.errors.limits" :busy="admin.loading.limits" :retry-label="t('common.retry')" @retry="admin.loadLimits(plan)" />
    <template v-else>
      <section class="flex flex-col gap-2">
        <div>
          <h2 class="text-ui font-semibold">
            {{ t('limits.plan_title', { plan }) }}
          </h2>
          <p class="text-ui text-base-content/70">
            {{ t('limits.plan_hint') }}
          </p>
        </div>
        <DataTable :columns="planColumns" :rows="admin.limits" row-key="key" :caption="t('limits.plan_title', { plan })" :loading="admin.loading.limits && !admin.limits.length" stacked>
          <template #cell-key="{ row }: { row: LimitRow }">
            <span class="flex flex-col">
              <span class="font-medium">{{ keyLabel(row.key) }}</span>
              <span class="font-mono text-xs text-base-content/70">{{ row.key }}</span>
            </span>
          </template>
          <template #cell-subjectKind="{ row }: { row: LimitRow }">
            {{ t(`limits.subject_${row.subjectKind}`) }}
          </template>
          <template #cell-defaultValue="{ row }: { row: LimitRow }">
            {{ shown(row.defaultValue) }}
          </template>
          <template #cell-planValue="{ row }: { row: LimitRow }">
            {{ shown(row.planValue) }}
          </template>
          <template #cell-effective="{ row }: { row: LimitRow }">
            <span class="font-medium">{{ shown(row.effective) }}</span>
          </template>
          <template #cell-actions="{ row }: { row: LimitRow }">
            <AppButton variant="ghost" size="xs" @click="edit.show({ kind: 'plan', subject: plan, key: row.key, value: row.planValue ?? row.defaultValue })">
              {{ t('common.edit') }}
            </AppButton>
          </template>
        </DataTable>
      </section>
      <section class="flex flex-col gap-2">
        <div class="flex flex-wrap items-end justify-between gap-2">
          <div>
            <h2 class="text-ui font-semibold">
              {{ t('limits.overrides_title') }}
            </h2>
            <p class="text-ui text-base-content/70">
              {{ t('limits.overrides_hint') }}
            </p>
          </div>
          <AppButton size="sm" @click="edit.show()">
            <Icon name="lucide:plus" size="16" class="shrink-0" aria-hidden="true" />
            {{ t('limits.add_override') }}
          </AppButton>
        </div>
        <DataTable :columns="overrideColumns" :rows="overrideRows" row-key="rowKey" :caption="t('limits.overrides_title')" stacked>
          <template #cell-subjectName="{ row }: { row: LimitOverride }">
            <span class="flex flex-col">
              <span class="font-medium">{{ row.subjectName || row.subjectId }}</span>
              <span class="font-mono text-xs text-base-content/70">{{ t(`limits.subject_${row.subjectKind}`) }} · {{ row.subjectId }}</span>
            </span>
          </template>
          <template #cell-key="{ row }: { row: LimitOverride }">
            {{ keyLabel(row.key) }}
          </template>
          <template #cell-value="{ row }: { row: LimitOverride }">
            {{ shown(row.value) }}
          </template>
          <template #cell-actions="{ row }: { row: LimitOverride }">
            <AppButton variant="ghost" size="xs" @click="edit.show({ kind: row.subjectKind as 'org', subject: row.subjectId, key: row.key, value: row.value })">
              {{ t('common.edit') }}
            </AppButton>
            <AppButton variant="ghost" size="xs" @click="clear.ask(row)">
              {{ t('limits.clear') }}
            </AppButton>
          </template>
          <template #empty>
            <EmptyState icon="lucide:sliders-horizontal" :title="t('limits.no_overrides')" />
          </template>
        </DataTable>
      </section>
    </template>
    <LimitEditModal :edit="edit" :orgs="admin.orgs" :users="admin.users" />
    <ConfirmModal
      :handle="clear"
      :title="t('limits.clear_title')"
      :body="t('limits.clear_body')"
      :confirm-label="t('limits.clear')"
      :cancel-label="t('common.cancel')"
    />
  </div>
</template>
