<script setup lang="ts">
import { useScopeLabel } from '#base/composables/useScopeLabel';
import { groupScopes } from './useRoleEdit';

const { disabled = false } = defineProps<{ disabled?: boolean }>();
const selected = defineModel<string[]>({ default: () => [] });
const { t } = useI18n();
const scopeLabel = useScopeLabel();
const groups = groupScopes();
</script>

<template>
  <div class="grid grid-cols-1 gap-3 sm:grid-cols-2 lg:grid-cols-3">
    <fieldset v-for="g in groups" :key="g.resource" class="fieldset rounded-box border border-base-300 px-3 py-2">
      <legend class="fieldset-legend text-ui">
        {{ t(`roles.group_${g.resource}`) }}
      </legend>
      <label v-for="s in g.scopes" :key="s.name" class="flex items-center gap-2 text-ui">
        <input v-model="selected" type="checkbox" :value="s.name" class="checkbox checkbox-xs rounded-sm" :disabled="disabled">{{ scopeLabel(s.name) }}
      </label>
    </fieldset>
  </div>
</template>
