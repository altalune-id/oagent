<script setup lang="ts">
import FormField from '#base/components/ui/FormField.vue';

const { error = '' } = defineProps<{ error?: string }>();
const sites = defineModel<string>({ required: true });
const { t } = useI18n();
</script>

<template>
  <FormField :label="t('widget.sites_label')" :hint="t('widget.sites_hint')" :error="error">
    <template #default="{ id, describedBy, invalid }">
      <textarea
        :id="id" v-model="sites" rows="3" class="textarea textarea-sm w-full font-mono text-ui" spellcheck="false"
        placeholder="https://shop.example.com" data-field="allowed_origins" :aria-describedby="describedBy" :aria-invalid="invalid || undefined"
      />
    </template>
  </FormField>
</template>
