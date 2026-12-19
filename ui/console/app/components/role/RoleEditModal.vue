<script setup lang="ts">
import type { ShownError } from '#base/lib/apperror/message';
import type { Role } from '../member/roles';
import AppButton from '#base/components/ui/AppButton.vue';
import AppModal from '#base/components/ui/AppModal.vue';
import ErrorText from '#base/components/ui/ErrorText.vue';
import FieldError from '#base/components/ui/FieldError.vue';
import { roles as builtins } from '../member/roles';
import PermissionGrid from './PermissionGrid.vue';

const { open = false, editing = false, busy = false, error = null, fieldErrors = {} } = defineProps<{
  open?: boolean,
  editing?: boolean,
  busy?: boolean,
  error?: ShownError | null,
  fieldErrors?: Record<string, string>,
}>();
const emit = defineEmits<{ submit: [], close: [], copy: [role: Role] }>();
const name = defineModel<string>('name', { default: '' });
const description = defineModel<string>('description', { default: '' });
const permissions = defineModel<string[]>('permissions', { default: () => [] });
const { t } = useI18n();
function onCopy(event: Event) {
  const select = event.target as HTMLSelectElement;
  if (select.value) {
    emit('copy', select.value as Role);
  }
  select.value = '';
}
</script>

<template>
  <AppModal :open="open" :title="editing ? t('roles.edit') : t('roles.create')" wide sticky-footer @close="emit('close')">
    <form id="role-form" novalidate class="space-y-3" @submit.prevent="emit('submit')">
      <ErrorText :error="error" />
      <div class="flex flex-col gap-1">
        <label class="flex flex-col gap-1">
          <span class="label text-ui text-base-content">{{ t('common.name') }}</span>
          <input
            v-model="name" type="text" class="input input-sm w-full text-ui" :class="{ 'input-error': fieldErrors.name }"
            autocomplete="off" :disabled="busy" :aria-invalid="!!fieldErrors.name" aria-describedby="role-name-error"
          >
        </label>
        <FieldError id="role-name-error" :message="fieldErrors.name" />
      </div>
      <div class="flex flex-col gap-1">
        <label class="flex flex-col gap-1">
          <span class="label text-ui text-base-content">{{ t('roles.description') }}</span>
          <textarea
            v-model="description" rows="2" class="textarea textarea-sm w-full text-ui" :class="{ 'textarea-error': fieldErrors.description }"
            :disabled="busy" :aria-invalid="!!fieldErrors.description" aria-describedby="role-description-error"
          />
        </label>
        <FieldError id="role-description-error" :message="fieldErrors.description" />
      </div>
      <label class="flex flex-col gap-1">
        <span class="label text-ui text-base-content">{{ t('roles.copy_from') }}</span>
        <select class="select select-sm w-full text-ui sm:w-64" :disabled="busy" @change="onCopy">
          <option value="">
            {{ t('roles.copy_pick') }}
          </option>
          <option v-for="r in builtins" :key="r" :value="r">
            {{ t(`members.role_${r}`) }}
          </option>
        </select>
      </label>
      <div class="flex flex-col gap-1">
        <span class="label text-ui text-base-content">{{ t('roles.permissions') }}</span>
        <PermissionGrid v-model="permissions" :disabled="busy" />
        <FieldError id="role-permissions-error" :message="fieldErrors.permissions" />
      </div>
    </form>
    <template #footer>
      <AppButton variant="ghost" size="sm" @click="emit('close')">
        {{ t('common.cancel') }}
      </AppButton>
      <AppButton type="submit" form="role-form" size="sm" :disabled="busy || !name.trim()">
        {{ t('common.save') }}
      </AppButton>
    </template>
  </AppModal>
</template>
