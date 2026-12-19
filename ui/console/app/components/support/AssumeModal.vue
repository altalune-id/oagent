<script setup lang="ts">
import type { ShownError } from '#base/lib/apperror/message';
import AppButton from '#base/components/ui/AppButton.vue';
import AppModal from '#base/components/ui/AppModal.vue';
import ErrorText from '#base/components/ui/ErrorText.vue';
import FormField from '#base/components/ui/FormField.vue';

export interface AssumeModalLabels {
  title: string;
  body: string;
  reason: string;
  required: string;
  cancel: string;
  submit: string;
}

const { open = false, busy = false, error = null, reasonError = '', maxLength = 500, labels } = defineProps<{
  open?: boolean,
  busy?: boolean,
  error?: ShownError | null,
  reasonError?: string,
  maxLength?: number,
  labels: AssumeModalLabels,
}>();

const emit = defineEmits<{ submit: [], close: [] }>();
const reason = defineModel<string>('reason', { required: true });
</script>

<template>
  <AppModal :open="open" :title="labels.title" @close="emit('close')">
    <form novalidate class="flex flex-col gap-3" @submit.prevent="emit('submit')">
      <p class="flex items-start gap-1.5 text-ui">
        <Icon name="lucide:shield-alert" size="16" class="mt-0.5 shrink-0 text-warning" aria-hidden="true" />
        {{ labels.body }}
      </p>
      <FormField :label="labels.reason" :error="reasonError" required :required-label="labels.required">
        <template #default="{ id, describedBy, invalid }">
          <textarea
            :id="id" v-model="reason" rows="3" :maxlength="maxLength" class="textarea textarea-sm w-full text-ui" :class="{ 'textarea-error': invalid }"
            :disabled="busy" :aria-invalid="invalid" :aria-describedby="describedBy"
          />
        </template>
        <template #hint-end>
          <span class="ms-auto text-xs text-base-content/70 tabular-nums" data-testid="reason-count">{{ reason.length }}/{{ maxLength }}</span>
        </template>
      </FormField>
      <ErrorText :error="error" />
    </form>
    <template #footer>
      <AppButton variant="ghost" size="sm" :disabled="busy" @click="emit('close')">
        {{ labels.cancel }}
      </AppButton>
      <AppButton size="sm" :busy="busy" @click="emit('submit')">
        {{ labels.submit }}
      </AppButton>
    </template>
  </AppModal>
</template>
