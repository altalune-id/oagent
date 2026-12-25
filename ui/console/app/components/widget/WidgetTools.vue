<script setup lang="ts">
import AppButton from '#base/components/ui/AppButton.vue';
import Section from '#base/components/ui/Section.vue';
import { useIntegrationsStore } from '~/stores/integrations';
import { useMcpServersStore } from '~/stores/mcpServers';
import { useWidgetsStore } from '~/stores/widgets';
import { visitorTools } from './visitorTools';

const { allowAnonymous, allowSigned, unpublished, configureLink } = defineProps<{
  allowAnonymous: boolean,
  allowSigned: boolean,
  unpublished: boolean,
  configureLink: string,
}>();
const { t } = useI18n();
const widgets = useWidgetsStore();
const servers = useMcpServersStore();
const integrations = useIntegrationsStore();
const tools = computed(() => (widgets.published ? visitorTools(widgets.published.grants, servers.items, integrations.items) : null));
</script>

<template>
  <Section v-if="allowAnonymous && tools" :title="t('widget.tools_title')" :description="t('widget.tools_hint')">
    <template #actions>
      <AppButton variant="outline" size="sm" :to="configureLink">
        {{ t('widget.tools_choose') }}
      </AppButton>
    </template>
    <ul v-if="tools.open.length" class="divide-y divide-base-300 rounded-box border border-base-300">
      <li v-for="tool in tools.open" :key="tool.name" class="px-4 py-2">
        <p class="font-mono text-xs break-words">
          {{ tool.name }}
        </p>
        <p class="text-xs break-words text-base-content/70">
          {{ t(tool.actsAs.key, tool.actsAs.params) }}
        </p>
      </li>
    </ul>
    <p v-else class="text-ui">
      {{ t('widget.tools_none') }}
    </p>
    <p class="text-xs text-base-content/70">
      {{ t('widget.tools_also_open') }}
    </p>
    <p v-if="unpublished" class="text-xs text-base-content/70">
      {{ t('widget.tools_unpublished') }}
    </p>
  </Section>
  <div v-if="allowSigned && tools?.approval.length" role="note" class="alert alert-info alert-soft items-start text-start text-base-content text-ui">
    <Icon name="lucide:shield-check" size="16" class="mt-0.5 shrink-0" aria-hidden="true" />
    <div class="min-w-0">
      <p class="font-semibold">
        {{ t('widget.approval_title') }}
      </p>
      <p class="break-words">
        {{ t('widget.approval_body', { tools: tools.approval.join(', ') }) }}
      </p>
    </div>
  </div>
</template>
