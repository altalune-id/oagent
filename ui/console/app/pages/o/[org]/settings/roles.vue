<script setup lang="ts">
import type { Column } from '#base/components/ui/types';
import AppButton from '#base/components/ui/AppButton.vue';
import ConfirmModal from '#base/components/ui/ConfirmModal.vue';
import DataTable from '#base/components/ui/DataTable.vue';
import EmptyState from '#base/components/ui/EmptyState.vue';
import ErrorText from '#base/components/ui/ErrorText.vue';
import LoadError from '#base/components/ui/LoadError.vue';
import LoadingStatus from '#base/components/ui/LoadingStatus.vue';
import PageHeader from '#base/components/ui/PageHeader.vue';
import RoleEditModal from '~/components/role/RoleEditModal.vue';
import { useRoleEdit } from '~/components/role/useRoleEdit';
import { useCan } from '~/composables/useCan';
import { useAuthStore } from '~/stores/auth';
import { useOrgsStore } from '~/stores/orgs';
import { useRolesStore } from '~/stores/roles';

const route = useRoute();
const { t } = useI18n();
const orgs = useOrgsStore();
await orgs.ensureLoaded();
await useAuthStore().load();
const org = computed(() => orgs.bySlug(route.params.org as string));
const canManage = useCan('role:write');
const roles = useRolesStore();
const edit = useRoleEdit(org.value?.id ?? '');
const { modalOpen, editing, name, description, permissions, busy, error, fieldErrors, remover } = edit;
const deleting = computed(() => remover.target.value as { name: string, memberCount: number } | null);
const deleteBody = computed(() => {
  const r = deleting.value;
  if (!r) {
    return '';
  }
  return r.memberCount > 0 ? t('roles.delete_held', { name: r.name, n: r.memberCount }, r.memberCount) : t('roles.delete_confirm', { name: r.name });
});

function load() {
  if (org.value) {
    void roles.load(org.value.id);
  }
}
load();

const columns = computed<Column[]>(() => [
  { key: 'name', label: t('common.name') },
  { key: 'permissions', label: t('roles.permissions') },
  { key: 'memberCount', label: t('roles.col_members'), align: 'end' },
  ...(canManage.value ? [{ key: 'actions', label: t('roles.col_actions'), hideLabel: true, align: 'end' as const }] : []),
]);

useHead({ title: () => `${org.value?.name ?? t('org.title')} · ${t('roles.title')} · OAgent` });
</script>

<template>
  <div v-if="org" class="flex flex-col gap-5">
    <PageHeader :title="t('roles.title')" :description="t('roles.subtitle')">
      <template v-if="canManage" #actions>
        <AppButton size="sm" @click="edit.open()">
          <Icon name="lucide:plus" size="16" class="shrink-0" aria-hidden="true" />
          {{ t('roles.create') }}
        </AppButton>
      </template>
    </PageHeader>
    <p v-if="!canManage" class="text-ui text-base-content/70">
      {{ t('roles.owner_only') }}
    </p>
    <ErrorText v-if="!modalOpen" :error="error" />
    <LoadError v-if="roles.error" :error="roles.error" :busy="roles.loading" :retry-label="t('common.retry')" @retry="load" />
    <LoadingStatus v-else-if="roles.loading && roles.items.length === 0" :label="t('common.loading')" />
    <EmptyState v-else-if="roles.items.length === 0" :title="t('roles.empty_title')" :body="t('roles.empty_body')" icon="lucide:shield" />
    <DataTable v-else fixed :caption="t('roles.title')" row-key="id" :columns="columns" :rows="roles.items">
      <template #cell-name="{ row }">
        <span class="flex min-w-0 flex-col">
          <span class="min-w-0 max-w-xs truncate font-medium" :title="row.name">{{ row.name }}</span>
          <span v-if="row.description" class="line-clamp-2 break-words text-xs text-base-content/70">{{ row.description }}</span>
        </span>
      </template>
      <template #cell-permissions="{ row }">
        <span class="whitespace-nowrap">{{ t('roles.permission_count', { n: row.permissions.length }, row.permissions.length) }}</span>
      </template>
      <template #cell-actions="{ row }">
        <span class="flex justify-end gap-1">
          <AppButton variant="ghost" size="xs" :aria-label="t('roles.edit_named', { name: row.name })" @click="edit.open(row.id)">
            <Icon name="lucide:pencil" size="14" class="shrink-0" aria-hidden="true" />
          </AppButton>
          <AppButton variant="ghost" size="xs" :aria-label="t('roles.delete_named', { name: row.name })" @click="edit.askDelete(row.id)">
            <Icon name="lucide:trash-2" size="14" class="shrink-0 text-error" aria-hidden="true" />
          </AppButton>
        </span>
      </template>
    </DataTable>
    <RoleEditModal
      v-if="canManage"
      v-model:name="name"
      v-model:description="description"
      v-model:permissions="permissions"
      :open="modalOpen"
      :editing="editing !== ''"
      :busy="busy"
      :error="error"
      :field-errors="fieldErrors"
      @copy="edit.copyFrom"
      @submit="edit.submit"
      @close="edit.close"
    />
    <ConfirmModal
      :handle="remover"
      :title="t('roles.delete_title')"
      :body="deleteBody"
      :confirm-label="t('common.delete')"
      :cancel-label="t('common.cancel')"
      :confirm-disabled="(deleting?.memberCount ?? 0) > 0"
    />
  </div>
</template>
