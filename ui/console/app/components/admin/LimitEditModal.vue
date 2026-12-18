<script setup lang="ts">
import type { LimitTargetKind, useLimitEdit } from './useLimitEdit';
import type { AdminOrg, AdminUser } from '~/stores/admin';
import AppButton from '#base/components/ui/AppButton.vue';
import AppModal from '#base/components/ui/AppModal.vue';
import ErrorText from '#base/components/ui/ErrorText.vue';
import FormField from '#base/components/ui/FormField.vue';
import { useLimitKeyLabel } from './useLimitEdit';

const { edit, orgs, users } = defineProps<{
  edit: ReturnType<typeof useLimitEdit>,
  orgs: AdminOrg[],
  users: AdminUser[],
}>();

const { t } = useI18n();
const { open, kind, subject, key, value, unlimited, busy, error, errors, subjectError, keyOptions, ready } = edit;
const kinds = ['org', 'user', 'project'] as const;
const label = useLimitKeyLabel();
</script>

<template>
  <AppModal :open="open" :title="kind === 'plan' ? t('limits.edit_plan_title', { plan: subject }) : t('limits.override_title')" @close="edit.hide()">
    <form novalidate class="flex flex-col gap-3" @submit.prevent="edit.submit()">
      <template v-if="kind !== 'plan'">
        <FormField v-slot="{ id }" :label="t('limits.target')">
          <select :id="id" :value="kind" class="select select-sm w-full text-ui" :disabled="busy" @change="edit.setKind(($event.target as HTMLSelectElement).value as LimitTargetKind)">
            <option v-for="k in kinds" :key="k" :value="k">
              {{ t(`limits.subject_${k}`) }}
            </option>
          </select>
        </FormField>
        <FormField v-slot="{ id, describedBy, invalid }" :label="t(`limits.subject_${kind}`)" :error="subjectError" :hint="kind === 'project' ? t('limits.project_hint') : ''">
          <select v-if="kind === 'org'" :id="id" v-model="subject" class="select select-sm w-full text-ui" :class="{ 'select-error': invalid }" :disabled="busy" :aria-invalid="invalid" :aria-describedby="describedBy">
            <option value="" disabled>
              {{ t('limits.choose_org') }}
            </option>
            <option v-for="o in orgs" :key="o.id" :value="o.id">
              {{ o.name }} ({{ o.id }})
            </option>
          </select>
          <select v-else-if="kind === 'user'" :id="id" v-model="subject" class="select select-sm w-full text-ui" :class="{ 'select-error': invalid }" :disabled="busy" :aria-invalid="invalid" :aria-describedby="describedBy">
            <option value="" disabled>
              {{ t('limits.choose_user') }}
            </option>
            <option v-for="u in users" :key="u.id" :value="u.id">
              {{ u.email }}
            </option>
          </select>
          <input v-else :id="id" v-model="subject" type="text" class="input input-sm w-full font-mono text-ui" :class="{ 'input-error': invalid }" :disabled="busy" :aria-invalid="invalid" :aria-describedby="describedBy">
        </FormField>
      </template>
      <FormField v-slot="{ id, describedBy, invalid }" :label="t('limits.col_key')" :error="errors.key">
        <select :id="id" v-model="key" class="select select-sm w-full text-ui" :class="{ 'select-error': invalid }" :disabled="busy || kind === 'plan'" :aria-invalid="invalid" :aria-describedby="describedBy">
          <option value="" disabled>
            {{ t('limits.choose_limit') }}
          </option>
          <option v-for="k in keyOptions" :key="k.key" :value="k.key">
            {{ label(k.key) }} ({{ k.key }})
          </option>
        </select>
      </FormField>
      <FormField v-slot="{ id, describedBy, invalid }" :label="t('limits.value')" :error="errors.value">
        <div class="flex flex-wrap items-center gap-3">
          <input :id="id" v-model.number="value" type="number" min="0" step="1" class="input input-sm w-32 text-ui" :class="{ 'input-error': invalid }" :disabled="busy || unlimited" :aria-invalid="invalid" :aria-describedby="describedBy">
          <label class="flex items-center gap-2 text-ui">
            <input v-model="unlimited" type="checkbox" class="toggle toggle-sm" :disabled="busy">
            {{ t('limits.unlimited') }}
          </label>
        </div>
      </FormField>
      <ErrorText :error="error" />
    </form>
    <template #footer>
      <AppButton variant="ghost" size="sm" :disabled="busy" @click="edit.hide()">
        {{ t('common.cancel') }}
      </AppButton>
      <AppButton size="sm" :busy="busy" :disabled="!ready" @click="edit.submit()">
        {{ t('common.save') }}
      </AppButton>
    </template>
  </AppModal>
</template>
