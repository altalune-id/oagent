<script setup lang="ts">
import type { SampleValue } from './card';
import FormField from '#base/components/ui/FormField.vue';

const { label, values, testid, hint = '', error = '', disabled = false } = defineProps<{ label: string, values: SampleValue[], testid: string, hint?: string, error?: string, disabled?: boolean }>();
const emit = defineEmits<{ pick: [value: SampleValue] }>();
const path = defineModel<string>({ required: true });
const { t } = useI18n();

const short = (s: string) => (s.length > 40 ? `${s.slice(0, 40)}…` : s);

function pick(event: Event) {
  const found = values.find(v => `=${v.path}` === (event.target as HTMLSelectElement).value);
  if (found) {
    path.value = found.path;
    emit('pick', found);
  }
}
</script>

<template>
  <FormField :label="label" :hint="hint" :error="error">
    <template #default="{ id, describedBy, invalid }">
      <!-- NOTE: the option values carry a mark, so the empty path of a whole result differs from no choice. -->
      <select v-if="values.length" class="select select-sm w-full text-ui" :data-testid="`${testid}-pick`" :aria-label="t('card.pick_for', { name: label })" :value="values.some(v => v.path === path) ? `=${path}` : ''" :disabled="disabled" @change="pick">
        <option value="" disabled>
          {{ t('card.pick') }}
        </option>
        <option v-for="v in values" :key="v.path" :value="`=${v.path}`">
          {{ v.name || t('card.whole_result') }} = {{ short(v.example) }}
        </option>
      </select>
      <input :id="id" v-model="path" type="text" class="input input-sm w-full font-mono text-xs" :class="{ 'input-error': invalid }" spellcheck="false" :data-testid="`${testid}-path`" :disabled="disabled" :aria-describedby="describedBy" :aria-invalid="invalid || undefined">
    </template>
  </FormField>
</template>
