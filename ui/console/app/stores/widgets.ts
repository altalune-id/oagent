import type { MessageInitShape } from '@bufbuild/protobuf';
import type { ShownError } from '#base/lib/apperror/message';
import type { CreateWidgetRequestSchema, GetWidgetUsageResponse, UpdateWidgetRequestSchema, Widget, WidgetDefaults, WidgetServer } from '#gen/widget/v1/widget_pb';
import { useErrorMessage } from '#base/composables/useErrorMessage';
import { errorCode } from '#base/lib/apperror/message';
import { fromWire } from '~/components/agent/configure/agentConfig';

const notFound = 'WGT002';

// useWidgetsStore holds the widget of the one agent on screen.
export const useWidgetsStore = defineStore('widgets', () => {
  const widget = ref<Widget | null>(null);
  const server = ref<WidgetServer | null>(null);
  const defaults = ref<WidgetDefaults | null>(null);
  const usage = ref<GetWidgetUsageResponse | null>(null);
  const loading = ref(false);
  const error = ref<ShownError | null>(null);
  const usageError = ref<ShownError | null>(null);
  const { $widgetClient: client, $agentClient: agents } = useNuxtApp();
  const errorMessage = useErrorMessage();
  // NOTE: null while unknown.
  const published = ref<ReturnType<typeof fromWire> | null>(null);
  const costLimitCents = computed(() => published.value?.maxCostCents ?? null);
  let latest = 0;

  async function load(agentId: string) {
    const mine = ++latest;
    loading.value = true;
    error.value = null;
    if (widget.value?.agentId !== agentId) {
      widget.value = null;
      server.value = null;
      usage.value = null;
    }
    try {
      const res = await client.getWidget({ agentId });
      if (mine === latest) {
        widget.value = res.widget ?? null;
        server.value = res.server ?? null;
        defaults.value = res.defaults ?? null;
      }
    } catch (e) {
      if (mine !== latest) {
        return;
      }
      if (errorCode(e) === notFound) {
        widget.value = null;
      } else {
        error.value = errorMessage(e, 'error.load_widget');
      }
    } finally {
      if (mine === latest) {
        loading.value = false;
      }
    }
  }

  async function loadUsage() {
    const id = widget.value?.id;
    if (!id) {
      return;
    }
    usageError.value = null;
    try {
      usage.value = await client.getWidgetUsage({ id });
    } catch (e) {
      usage.value = null;
      usageError.value = errorMessage(e, 'error.load_widget_usage');
    }
  }

  // NOTE: what visitors get is the published version; with none published it is an empty config.
  async function loadPublished(agentId: string) {
    published.value = null;
    try {
      const res = await agents.listAgentVersions({ agentId, limit: 1 });
      published.value = fromWire(res.versions[0]?.config);
    } catch {
      // NOTE: the server still refuses anonymous visitors without a limit; the page just can't say so early.
      published.value = null;
    }
  }

  async function create(request: MessageInitShape<typeof CreateWidgetRequestSchema> & { agentId: string }) {
    await client.createWidget(request);
    await load(request.agentId);
  }

  async function save(settings: MessageInitShape<typeof UpdateWidgetRequestSchema>) {
    const current = widget.value!;
    const res = await client.updateWidget({ ...settings, id: current.id, expectedUpdatedAt: current.updatedAt });
    widget.value = res.widget ?? current;
  }

  async function endSessions() {
    const current = widget.value!;
    const res = await client.endWidgetSessions({ id: current.id });
    widget.value = res.widget ?? current;
  }

  async function remove() {
    await client.deleteWidget({ id: widget.value!.id });
    widget.value = null;
    usage.value = null;
  }

  return { widget, server, defaults, usage, published, costLimitCents, loading, error, usageError, load, loadUsage, loadPublished, create, save, endSessions, remove };
});
