<script setup lang="ts">
import AppButton from '#base/components/ui/AppButton.vue';
import ErrorText from '#base/components/ui/ErrorText.vue';
import PageHeader from '#base/components/ui/PageHeader.vue';
import Section from '#base/components/ui/Section.vue';
import { useWidgetCreate } from './useWidgetCreate';
import WidgetCap from './WidgetCap.vue';
import WidgetSites from './WidgetSites.vue';
import WidgetWho from './WidgetWho.vue';

const { agent, costLimitCents, configureLink, resets } = defineProps<{
  agent: { id: string, name: string },
  costLimitCents: number | null,
  configureLink: string,
  resets: string,
}>();
const emit = defineEmits<{ created: [], cancel: [] }>();
const { t } = useI18n();
const form = useWidgetCreate(agent, () => costLimitCents);
const { anonymous, signed, sites, cap, busy, errors, formError } = form;
const root = ref<HTMLFormElement | null>(null);

async function submit() {
  if (await form.submit()) {
    emit('created');
    return;
  }
  await nextTick();
  const field = ['who', 'allowed_origins', 'daily_run_cap'].find(name => errors.value[name]) ?? (form.blockedByCost.value ? 'cost' : '');
  root.value?.querySelector<HTMLElement>(`[data-field="${field}"]`)?.focus();
}
</script>

<template>
  <form ref="root" class="flex max-w-3xl flex-col gap-4" novalidate @submit.prevent="submit">
    <PageHeader :title="t('widget.create_title')" :description="t('widget.create_subtitle')" />
    <Section :title="t('widget.who_title')" :description="t('widget.who_hint')">
      <WidgetWho v-model:anonymous="anonymous" v-model:signed="signed" :error="errors.who" />
      <p v-if="signed" role="note" class="text-xs text-base-content/70">
        {{ t('widget.signed_needs_key') }}
      </p>
    </Section>
    <Section :title="t('widget.sites_title')">
      <WidgetSites v-model="sites" :error="errors.allowed_origins" />
    </Section>
    <Section v-if="anonymous" :title="t('widget.budget_title')">
      <WidgetCap v-model="cap" optional :error="errors.daily_run_cap" :cost-limit-cents="costLimitCents" :configure-link="configureLink" :resets="resets" />
    </Section>
    <ErrorText :error="formError" />
    <div class="flex flex-wrap gap-2">
      <AppButton type="submit" size="sm" :busy="busy">
        {{ t('widget.create') }}
      </AppButton>
      <AppButton variant="ghost" size="sm" :disabled="busy" @click="emit('cancel')">
        {{ t('common.cancel') }}
      </AppButton>
    </div>
  </form>
</template>
