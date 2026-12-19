<script setup lang="ts">
import type { Column } from '#base/components/ui/types';
import type { AdminUser } from '~/stores/admin';
import AppButton from '#base/components/ui/AppButton.vue';
import ConfirmModal from '#base/components/ui/ConfirmModal.vue';
import DataTable from '#base/components/ui/DataTable.vue';
import FormField from '#base/components/ui/FormField.vue';
import LoadError from '#base/components/ui/LoadError.vue';
import PageHeader from '#base/components/ui/PageHeader.vue';
import { useConfirm } from '#base/composables/useConfirm';
import { useDates } from '#base/composables/useDates';
import { useAdminStore } from '~/stores/admin';

interface Pending { user: AdminUser; suspend: boolean; }

const { t } = useI18n();
const { moment } = useDates('—');
const admin = useAdminStore();
void admin.loadUsers();

const reason = ref('');
const confirm = useConfirm<Pending>(p => (p.suspend ? admin.suspend(p.user.id, reason.value) : admin.unsuspend(p.user.id)), 'error.admin_suspend');

function ask(p: Pending) {
  reason.value = '';
  confirm.ask(p);
}
const pending = computed(() => confirm.target.value);

const columns = computed<Column[]>(() => [
  { key: 'email', label: t('admin.col_email') },
  { key: 'orgCount', label: t('admin.col_orgs'), align: 'end' },
  { key: 'lastSignInAt', label: t('admin.col_last_sign_in'), muted: true },
  { key: 'status', label: t('admin.col_status'), width: 'w-32' },
  { key: 'actions', label: t('admin.col_actions'), hideLabel: true, align: 'end', width: 'w-28' },
]);

useHead({ title: () => `${t('admin.users_title')} · OAgent` });
</script>

<template>
  <div class="flex flex-col gap-4">
    <PageHeader :title="t('admin.users_title')" :description="t('admin.users_subtitle')" />
    <LoadError v-if="admin.errors.users" :error="admin.errors.users" :busy="admin.loading.users" :retry-label="t('common.retry')" @retry="admin.loadUsers()" />
    <DataTable v-else :columns="columns" :rows="admin.users" row-key="id" :caption="t('admin.users_title')" fixed :loading="admin.loading.users && !admin.users.length" stacked>
      <template #cell-email="{ row }: { row: AdminUser }">
        <span class="flex min-w-0 flex-col">
          <span class="break-all font-medium">{{ row.email }}</span>
          <span v-if="row.name" class="text-xs text-base-content/70">{{ row.name }}</span>
        </span>
      </template>
      <template #cell-lastSignInAt="{ row }: { row: AdminUser }">
        <span class="whitespace-nowrap">{{ moment(row.lastSignInAt) }}</span>
      </template>
      <template #cell-status="{ row }: { row: AdminUser }">
        <span class="inline-flex flex-wrap gap-1" data-testid="status">
          <span v-if="row.staff" class="badge badge-sm badge-ghost">{{ t('admin.staff') }}</span>
          <span v-if="row.suspendedAt" class="badge badge-sm badge-error badge-soft text-base-content" :title="moment(row.suspendedAt)">{{ t('admin.suspended') }}</span>
          <span v-if="!row.staff && !row.suspendedAt" class="badge badge-sm badge-success badge-soft text-base-content">{{ t('admin.active') }}</span>
        </span>
      </template>
      <template #cell-actions="{ row }: { row: AdminUser }">
        <template v-if="!row.staff">
          <AppButton v-if="row.suspendedAt" variant="ghost" size="xs" @click="ask({ user: row, suspend: false })">
            {{ t('admin.unsuspend') }}
          </AppButton>
          <AppButton v-else variant="ghost" size="xs" @click="ask({ user: row, suspend: true })">
            {{ t('admin.suspend') }}
          </AppButton>
        </template>
      </template>
    </DataTable>
    <ConfirmModal
      :handle="confirm"
      :title="pending?.suspend ? t('admin.suspend_title') : t('admin.unsuspend_title')"
      :body="pending?.suspend ? t('admin.suspend_body', { email: pending.user.email }) : t('admin.unsuspend_body', { email: pending?.user.email ?? '' })"
      :confirm-label="pending?.suspend ? t('admin.suspend') : t('admin.unsuspend')"
      :cancel-label="t('common.cancel')"
      :confirm-variant="pending?.suspend ? 'error' : 'primary'"
    >
      <FormField v-if="pending?.suspend" v-slot="{ id }" :label="t('admin.suspend_reason')" :hint="t('admin.suspend_reason_hint')" class="mt-3">
        <textarea :id="id" v-model="reason" rows="2" maxlength="500" class="textarea textarea-sm w-full text-ui" :disabled="confirm.busy.value" />
      </FormField>
    </ConfirmModal>
  </div>
</template>
