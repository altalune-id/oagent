<script setup lang="ts">
import AppButton from '#base/components/ui/AppButton.vue';
import LoadError from '#base/components/ui/LoadError.vue';
import PageHeader from '#base/components/ui/PageHeader.vue';
import Section from '#base/components/ui/Section.vue';
import StatusLabel from '#base/components/ui/StatusLabel.vue';
import { useAgentPage } from '~/components/agent/useAgentPage';
import { nextReset } from '~/components/widget/resetTime';
import WidgetCreate from '~/components/widget/WidgetCreate.vue';
import WidgetSettings from '~/components/widget/WidgetSettings.vue';
import { useCan } from '~/composables/useCan';
import { useIntegrationsStore } from '~/stores/integrations';
import { useWidgetsStore } from '~/stores/widgets';

const { t, locale } = useI18n();
const { agent, base } = await useAgentPage();
const store = useWidgetsStore();
const canEdit = useCan('widget:write');
const creating = ref(false);

void useIntegrationsStore().load(agent.value.projectId);

await Promise.all([store.load(agent.value.id), store.loadPublished(agent.value.id)]);

const resets = computed(() => nextReset(new Date(), locale.value));

useHead({ title: () => `${agent.value.name} · ${t('widget.title')} · OAgent` });
</script>

<template>
  <LoadError v-if="!store.widget && store.error" :error="store.error" :busy="store.loading" :retry-label="t('common.retry')" @retry="store.load(agent.id)" />
  <WidgetSettings v-else-if="store.widget" :key="store.widget.id" :agent-id="agent.id" :unpublished="!!agent.unpublishedChanges" :published="!!agent.publishedVersion" :configure-link="base" :resets="resets" />
  <WidgetCreate
    v-else-if="creating" :agent="agent" :cost-limit-cents="store.costLimitCents" :configure-link="base" :resets="resets"
    @created="creating = false" @cancel="creating = false"
  />
  <div v-else class="flex max-w-3xl flex-col gap-4">
    <PageHeader :title="t('widget.title')" :description="t('widget.subtitle')" />
    <Section :title="t('widget.empty_title')" :description="t('widget.empty_forms')">
      <StatusLabel tone="neutral" :label="t('widget.not_set_up')" />
      <p class="text-ui">
        {{ t('widget.empty_body', { agent: agent.name }) }}
      </p>
      <div v-if="canEdit">
        <AppButton size="sm" @click="creating = true">
          <Icon name="lucide:plus" size="16" aria-hidden="true" />
          {{ t('widget.create') }}
        </AppButton>
      </div>
    </Section>
  </div>
</template>
