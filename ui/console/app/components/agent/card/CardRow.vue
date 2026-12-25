<script setup lang="ts">
import type { AgentToolConfig, CardConfig } from '~/components/agent/configure/agentConfig';
import type { FieldError as DraftFieldError } from '~/components/agent/configure/useAgentDraft';
import AppButton from '#base/components/ui/AppButton.vue';
import FieldError from '#base/components/ui/FieldError.vue';
import CardEditor from './CardEditor.vue';

const { grant, toolName, fieldError = null, disabled = false } = defineProps<{ grant: AgentToolConfig, toolName: string, fieldError?: DraftFieldError | null, disabled?: boolean }>();
const emit = defineEmits<{ change: [next: AgentToolConfig] }>();
const { t } = useI18n();
const errorId = useId();
const editing = ref(false);
let opener: HTMLElement | null = null;

const everyone = computed(() => !!grant.visitors && !grant.requireApproval);
// NOTE: a refusal that names no tool is shown on every tool with a card.
const refused = computed(() => (fieldError?.reason === 'card' && grant.card && (!fieldError.name || fieldError.name === grant.name) ? { field: fieldError.field ?? '', message: t('card.refused') } : null));

const action = computed(() => (grant.card ? 'edit' : 'add'));

function open(event: Event) {
  opener = event.currentTarget as HTMLElement;
  editing.value = true;
}

// NOTE: the dialog is removed, not closed, so the browser gives no focus back.
async function close() {
  editing.value = false;
  await nextTick();
  opener?.focus();
}

function save(card?: CardConfig) {
  const { card: _, ...rest } = grant;
  emit('change', card ? { ...rest, card } : rest);
  if (editing.value) {
    close();
  }
}
</script>

<template>
  <div class="flex flex-col gap-1" data-testid="card-row">
    <div class="flex flex-wrap items-center gap-2">
      <span>{{ t('card.show') }}</span>
      <a v-if="disabled && grant.card" href="#" role="button" class="link text-xs" :aria-label="t('card.view_of', { tool: toolName })" data-testid="card-edit" @click.prevent="open">
        {{ t('card.view') }}
      </a>
      <AppButton v-else-if="!disabled" variant="neutral" soft size="xs" :aria-label="t(`card.${action}_of`, { tool: toolName })" data-testid="card-edit" @click="open">
        {{ t(`card.${action}`) }}
      </AppButton>
      <AppButton v-if="grant.card && !disabled" variant="plain" size="xs" :aria-label="t('card.remove_of', { tool: toolName })" data-testid="card-remove" @click="save()">
        {{ t('card.remove') }}
      </AppButton>
    </div>
    <p v-if="grant.card" class="text-xs text-base-content/70">
      {{ t(everyone ? 'card.who_all' : 'card.who_signed') }}
    </p>
    <FieldError :id="errorId" :message="refused?.message" />
    <!-- NOTE: a viewer's form is one disabled fieldset, which would take the dialog's Close with it. -->
    <Teleport to="body" :disabled="!disabled">
      <CardEditor v-if="editing" :tool-name="toolName" :everyone="everyone" :card="grant.card" :server-error="refused" :disabled="disabled" @apply="save" @close="close" />
    </Teleport>
  </div>
</template>
