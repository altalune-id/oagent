<script setup lang="ts">
import type { ShownError } from '#base/lib/apperror/message';
import type { GetWidgetUsageResponse } from '#gen/widget/v1/widget_pb';
import type { WidgetForm } from './widgetForm';
import AppButton from '#base/components/ui/AppButton.vue';
import ErrorText from '#base/components/ui/ErrorText.vue';
import Section from '#base/components/ui/Section.vue';
import { useUnits } from '~/composables/useUnits';
import WidgetCap from './WidgetCap.vue';
import WidgetSites from './WidgetSites.vue';
import WidgetWho from './WidgetWho.vue';

const { errors, usage, usageError, costLimitCents, configureLink, resets, canEdit } = defineProps<{
  errors: Record<string, string>,
  usage: GetWidgetUsageResponse | null,
  usageError: ShownError | null,
  costLimitCents: number | null,
  configureLink: string,
  resets: string,
  canEdit: boolean,
  // NOTE: ending the chats reloads the widget, which would drop unsaved edits.
  dirty: boolean,
}>();
const emit = defineEmits<{ endSessions: [], remove: [] }>();
const form = defineModel<WidgetForm>({ required: true });
const { t } = useI18n();
const { count } = useUnits();
</script>

<template>
  <Section v-if="form.allowAnonymous" :title="t('widget.usage_title')" :description="t('widget.usage_hint', { time: resets })">
    <ErrorText :error="usageError" />
    <div v-if="usage" class="flex flex-col gap-2">
      <p class="flex items-baseline gap-2 tabular-nums">
        <span class="text-2xl font-semibold">{{ count(usage.runs) }}</span>
        <span class="text-ui">{{ usage.dailyRunCap === undefined ? t('widget.usage_replies') : t('widget.usage_of', { cap: count(usage.dailyRunCap) }) }}</span>
      </p>
      <progress v-if="usage.dailyRunCap" class="progress w-full" :value="usage.runs" :max="usage.dailyRunCap" :aria-label="t('widget.usage_title')" />
    </div>
  </Section>

  <fieldset class="flex min-w-0 flex-col gap-4" :disabled="!canEdit">
    <Section :title="t('widget.who_title')" :description="t('widget.who_hint')">
      <WidgetWho v-model:anonymous="form.allowAnonymous" v-model:signed="form.allowSigned" :error="errors.who" />
    </Section>
    <Section v-if="form.allowAnonymous" :title="t('widget.budget_title')">
      <WidgetCap v-model="form.cap" :error="errors.daily_run_cap" :cost-limit-cents="costLimitCents" :configure-link="configureLink" :resets="resets" />
    </Section>
    <slot name="tools" />
    <Section :title="t('widget.sites_title')">
      <WidgetSites v-model="form.sites" :error="errors.allowed_origins" />
      <p class="text-xs text-base-content/70">
        {{ t('widget.sites_removal_note') }}
      </p>
    </Section>
    <Section :title="t('widget.end_sessions_title')" :description="t('widget.end_sessions_hint')">
      <div class="flex flex-col items-start gap-1">
        <AppButton variant="outline" size="sm" :disabled="dirty" @click="emit('endSessions')">
          <Icon name="lucide:log-out" size="16" aria-hidden="true" />
          {{ t('widget.end_sessions') }}
        </AppButton>
        <p v-if="dirty" class="text-xs text-base-content/70">
          {{ t('widget.end_sessions_save_first') }}
        </p>
      </div>
    </Section>
    <Section :title="t('widget.delete_title')" :description="t('widget.delete_hint')" tone="danger">
      <div>
        <AppButton variant="error" size="sm" @click="emit('remove')">
          {{ t('widget.delete') }}
        </AppButton>
      </div>
    </Section>
  </fieldset>
</template>
