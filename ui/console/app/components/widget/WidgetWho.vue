<script setup lang="ts">
import FieldError from '#base/components/ui/FieldError.vue';

const { error = '' } = defineProps<{ error?: string }>();
const anonymous = defineModel<boolean>('anonymous', { required: true });
const signed = defineModel<boolean>('signed', { required: true });
const { t } = useI18n();
const errorId = useId();
</script>

<template>
  <fieldset class="flex flex-col gap-2" :aria-describedby="error ? errorId : undefined">
    <legend class="sr-only">
      {{ t('widget.who_title') }}
    </legend>
    <label class="flex cursor-pointer items-start gap-3 rounded-box border border-base-300 px-4 py-3 has-checked:border-base-content">
      <input v-model="anonymous" type="checkbox" class="checkbox checkbox-sm mt-0.5 rounded-sm" data-field="who">
      <span class="flex min-w-0 flex-col gap-0.5">
        <span class="text-ui font-semibold">{{ t('widget.who_anyone') }}</span>
        <span class="text-ui">{{ t('widget.who_anyone_hint') }}</span>
        <span class="text-xs text-base-content/70">{{ t('widget.who_anyone_limits') }}</span>
      </span>
    </label>
    <label class="flex cursor-pointer items-start gap-3 rounded-box border border-base-300 px-4 py-3 has-checked:border-base-content">
      <input v-model="signed" type="checkbox" class="checkbox checkbox-sm mt-0.5 rounded-sm">
      <span class="flex min-w-0 flex-col gap-0.5">
        <span class="text-ui font-semibold">{{ t('widget.who_signed') }}</span>
        <span class="text-ui">{{ t('widget.who_signed_hint') }}</span>
        <span class="text-xs text-base-content/70">{{ t('widget.who_signed_limits') }}</span>
      </span>
    </label>
    <FieldError :id="errorId" :message="error" />
  </fieldset>
</template>
