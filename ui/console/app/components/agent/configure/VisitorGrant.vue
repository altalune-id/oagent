<script setup lang="ts">
import type { AgentToolConfig } from './agentConfig';
import type { ToolHint } from '~/stores/mcpServers';
import FormField from '#base/components/ui/FormField.vue';
import { visitorSwitch } from '~/components/widget/visitorTools';

const { grant, hint = undefined, disabled = false } = defineProps<{ grant: AgentToolConfig, hint?: ToolHint, disabled?: boolean }>();
const emit = defineEmits<{ change: [next: AgentToolConfig] }>();
const { t } = useI18n();
const hintId = useId();
const rule = computed(() => visitorSwitch(hint, grant));

function set(patch: Partial<AgentToolConfig>) {
  emit('change', { ...grant, ...patch });
}
</script>

<template>
  <div class="flex flex-col gap-3">
    <div v-if="rule.shown" class="flex flex-col gap-1">
      <label class="flex items-center gap-2" :class="{ 'text-base-content/70': rule.disabled }">
        <input
          type="checkbox" class="toggle toggle-sm" data-testid="visitors" :checked="!rule.disabled && !!grant.visitors" :disabled="disabled || rule.disabled" :aria-describedby="hintId"
          @change="set({ visitors: ($event.target as HTMLInputElement).checked || undefined })"
        >
        {{ t('grants.visitors') }}
      </label>
      <p :id="hintId" class="text-xs text-base-content/70">
        {{ rule.disabled ? t('grants.visitors_needs_approval') : t('grants.visitors_hint') }}
      </p>
    </div>
    <div class="grid items-start gap-3 sm:grid-cols-2">
      <FormField :label="t('grants.label_running')">
        <template #default="{ id }">
          <input :id="id" type="text" maxlength="60" class="input input-sm w-full text-ui" :value="grant.labelRunning ?? ''" :disabled="disabled" :placeholder="t('grants.label_running_default')" @input="set({ labelRunning: ($event.target as HTMLInputElement).value || undefined })">
        </template>
      </FormField>
      <FormField :label="t('grants.label_done')">
        <template #default="{ id }">
          <input :id="id" type="text" maxlength="60" class="input input-sm w-full text-ui" :value="grant.labelDone ?? ''" :disabled="disabled" :placeholder="t('grants.label_done_default')" @input="set({ labelDone: ($event.target as HTMLInputElement).value || undefined })">
        </template>
      </FormField>
    </div>
  </div>
</template>
