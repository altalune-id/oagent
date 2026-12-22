import type { ShownError } from '#base/lib/apperror/message';
import type { Integration as IntegrationPB } from '#gen/integration/v1/integration_pb';
import { timestampDate } from '@bufbuild/protobuf/wkt';
import { useErrorMessage } from '#base/composables/useErrorMessage';
import { IntegrationStatus } from '#gen/integration/v1/integration_pb';

export interface Integration {
  catalogId: string;
  name: string;
  description: string;
  toolPrefix: string;
  status: 'not_connected' | 'connected' | 'reconnect_needed';
  reason: string;
  mcpServerId: string;
  account: string;
  issuerHost: string;
  connectedById: string;
  connectedByName: string;
  connectedAt: Date | null;
}

function toStatus(status: IntegrationStatus): Integration['status'] {
  if (status === IntegrationStatus.CONNECTED) {
    return 'connected';
  }
  return status === IntegrationStatus.RECONNECT_NEEDED ? 'reconnect_needed' : 'not_connected';
}

export function toIntegration(i: IntegrationPB): Integration {
  return {
    catalogId: i.catalogId,
    name: i.name,
    description: i.description,
    toolPrefix: i.toolPrefix,
    status: toStatus(i.status),
    reason: i.reason,
    mcpServerId: i.mcpServerId,
    account: i.account,
    issuerHost: i.issuerHost,
    connectedById: i.connectedById,
    connectedByName: i.connectedByName,
    connectedAt: i.connectedAt ? timestampDate(i.connectedAt) : null,
  };
}

// useIntegrationsStore lists the catalog of a project with each entry's connection state.
export const useIntegrationsStore = defineStore('integrations', () => {
  const { $integrationClient: client } = useNuxtApp();
  const errorMessage = useErrorMessage();
  const items = ref<Integration[]>([]);
  const loading = ref(false);
  const loaded = ref(false);
  const error = ref<ShownError | null>(null);
  let latest = 0;

  async function load(projectId: string) {
    const mine = ++latest;
    loading.value = true;
    error.value = null;
    try {
      const res = await client.listIntegrations({ projectId });
      if (mine === latest) {
        items.value = res.integrations.map(toIntegration);
        loaded.value = true;
      }
    } catch (e) {
      if (mine === latest) {
        error.value = errorMessage(e, 'error.load_integrations');
      }
    } finally {
      if (mine === latest) {
        loading.value = false;
      }
    }
  }

  async function disconnect(projectId: string, catalogId: string) {
    const res = await client.disconnectIntegration({ projectId, catalogId });
    if (res.integration) {
      const next = toIntegration(res.integration);
      items.value = items.value.map(i => (i.catalogId === catalogId ? next : i));
    }
  }

  return { items, loading, loaded, error, load, disconnect };
});
