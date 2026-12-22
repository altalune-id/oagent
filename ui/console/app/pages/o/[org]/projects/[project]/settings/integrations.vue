<script setup lang="ts">
import type { IntegrationListLabels } from '~/components/integration/IntegrationList.vue';
import type { Integration } from '~/stores/integrations';
import { confirmHandle } from '#base/components/ui/confirmHandle';
import ConfirmModal from '#base/components/ui/ConfirmModal.vue';
import EmptyState from '#base/components/ui/EmptyState.vue';
import LoadError from '#base/components/ui/LoadError.vue';
import LoadingStatus from '#base/components/ui/LoadingStatus.vue';
import PageHeader from '#base/components/ui/PageHeader.vue';
import { useToast } from '#base/components/ui/toast';
import { useErrorMessage } from '#base/composables/useErrorMessage';
import { connectOutcome } from '~/components/integration/connectOutcome';
import IntegrationList from '~/components/integration/IntegrationList.vue';
import ProjectReadOnlyNote from '~/components/project/ProjectReadOnlyNote.vue';
import { useProject } from '~/components/project/useProject';
import { useCan } from '~/composables/useCan';
import { siblingURL } from '~/lib/auth/urls';
import { useAuthStore } from '~/stores/auth';
import { useIntegrationsStore } from '~/stores/integrations';

const { t, te } = useI18n();
const route = useRoute();
const router = useRouter();
const { project } = useProject();
const canWrite = useCan('mcpserver:write');
const store = useIntegrationsStore();
const toast = useToast();
const errorMessage = useErrorMessage();
const apiUrl = useRuntimeConfig().public.apiUrl as string;
const returnTo = window.location.pathname;

const items = computed(() => store.items.map(i => (te(`integrations.description.${i.catalogId}`) ? { ...i, description: t(`integrations.description.${i.catalogId}`) } : i)));
const labels: IntegrationListLabels = {
  connect: t('integrations.connect'),
  reconnect: t('integrations.reconnect'),
  disconnect: t('integrations.disconnect'),
  actsAs: t('integrations.acts_as'),
  status: { connected: t('integrations.status_connected'), not_connected: t('integrations.status_not_connected'), reconnect_needed: t('integrations.status_reconnect_needed') },
  connectedAs: i => t('integrations.connected_as', { account: i.account, host: i.issuerHost, member: i.connectedByName }),
  reason: i => t(`apperror.MCS010_${i.reason}`),
  connectHint: i => t('integrations.connect_hint', { name: i.name }),
};

const disconnecting = confirmHandle<Integration>(async (i) => {
  await store.disconnect(project.value!.id, i.catalogId);
  toast.push('success', t('integrations.disconnected', { name: i.name }));
}, e => errorMessage(e, 'error.disconnect_integration'));

const outcome = connectOutcome(route.query.connect as string | undefined);
if (outcome) {
  toast.push(outcome.tone, t(outcome.key));
  const { connect: _connect, ...query } = route.query;
  void router.replace({ query });
}

void store.load(project.value!.id);

useHead({ title: () => `${t('integrations.title')} · ${project.value?.name ?? ''} · OAgent` });

await useAuthStore().load();
</script>

<template>
  <div class="flex flex-col gap-4">
    <PageHeader :title="t('integrations.title')" :description="t('integrations.subtitle')" />
    <ProjectReadOnlyNote v-if="!canWrite" :text="t('project.read_only')" />

    <LoadError v-if="store.error" :error="store.error" :busy="store.loading" :retry-label="t('common.retry')" @retry="store.load(project!.id)" />
    <LoadingStatus v-else-if="!store.loaded" :label="t('common.loading')" />
    <EmptyState v-else-if="!items.length" icon="lucide:blocks" :title="t('integrations.empty')" :body="t('integrations.empty_body')" />
    <IntegrationList
      v-else
      :items="items"
      :can-write="canWrite"
      :project-id="project!.id"
      :return-to="returnTo"
      :action-for="id => siblingURL(apiUrl, `/integrations/${id}/connect`)"
      :labels="labels"
      @disconnect="id => disconnecting.ask(items.find(i => i.catalogId === id)!)"
    />

    <ConfirmModal
      :handle="disconnecting"
      :title="t('integrations.disconnect')"
      :body="t('integrations.disconnect_confirm', { name: disconnecting.target.value?.name ?? '' })"
      :confirm-label="t('integrations.disconnect')"
      :cancel-label="t('common.cancel')"
    />
  </div>
</template>
