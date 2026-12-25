import type { ShownError } from '#base/lib/apperror/message';
import type { AgentConfig, AgentLimits, AgentState, ChangeNames } from './agentConfig';
import { useToast } from '#base/components/ui/toast';
import { useErrorMessage } from '#base/composables/useErrorMessage';
import { errorCode, errorMeta } from '#base/lib/apperror/message';
import { useUnits } from '~/composables/useUnits';
import { useAgentsStore } from '~/stores/agents';
import { changes, fromWire, limitsOf, promptTooLong, stateOf, toWire } from './agentConfig';

export const autosaveDelayMs = 1000;

export interface FieldError {
  reason: string;
  name?: string;
  // field is the part of a card that was refused.
  field?: string;
  message: string;
}

function fieldErrorOf(e: unknown, message: string): FieldError | null {
  const { reason = '', name, field = '' } = errorMeta(e);
  if (errorCode(e) === 'GEN004') {
    // NOTE: the request rules count the grants and fields in the path, the config rules don't.
    const card = /^config\.mcp_servers\.tools\.card\.(.+)$/.exec(field.replace(/\[\d+\]/g, ''));
    if (card) {
      return { reason: 'card', field: card[1], ...(name ? { name } : {}), message };
    }
    return field.startsWith('config.web.') ? { reason: field, message } : null;
  }
  if (errorCode(e) !== 'AGT007') {
    return null;
  }
  return reason === 'unapproved_tool' ? { reason, name, message } : { reason, message };
}

// useAgentDraft loads an agent's draft and live version, autosaves edits through UpdateAgentDraft and publishes them.
export function useAgentDraft(agentId: string, names: ChangeNames) {
  const { $agentClient: client } = useNuxtApp();
  const errorMessage = useErrorMessage();
  const agents = useAgentsStore();
  const toast = useToast();
  const { t } = useI18n();

  const config = ref<AgentConfig>(fromWire());
  const state = ref<AgentState | null>(null);
  const live = ref<AgentConfig | undefined>();
  const limits = ref<AgentLimits>(limitsOf());
  const loadError = ref<ShownError | null>(null);
  const saveError = ref<ShownError | null>(null);
  const publishError = ref<ShownError | null>(null);
  const fieldError = ref<FieldError | null>(null);
  const saving = ref(false);
  const publishing = ref(false);
  const dirty = ref(false);
  let timer: ReturnType<typeof setTimeout> | undefined;
  let saved = '';
  let leaveBlocked = false;
  let inflight: Promise<boolean> | null = null;

  const { money } = useUnits();
  const diff = computed(() => changes(config.value, live.value, money, names));
  const wireBody = () => JSON.stringify(toWire(config.value));

  function track(next: AgentState) {
    state.value = next;
    agents.setPublishState(agentId, { publishedVersion: next.publishedVersion, unpublishedChanges: next.unpublishedChanges, providerId: next.draft.providerId, model: next.draft.model, transcriptionModel: next.draft.transcriptionModel });
  }

  function apply(next: AgentState) {
    track(next);
    config.value = next.draft;
    saved = JSON.stringify(toWire(next.draft));
  }

  async function load() {
    loadError.value = null;
    try {
      const [got, versions] = await Promise.all([
        client.getAgent({ id: agentId }),
        client.listAgentVersions({ agentId, limit: 1 }),
      ]);
      if (got.agent) {
        apply(stateOf(got.agent));
      }
      limits.value = limitsOf(got.defaults);
      live.value = versions.versions?.[0]?.config ? fromWire(versions.versions[0].config) : undefined;
    } catch (e) {
      loadError.value = errorMessage(e, 'error.load_agent');
    }
  }

  function schedule() {
    clearTimeout(timer);
    timer = setTimeout(save, autosaveDelayMs);
  }

  async function send(body: string) {
    saving.value = true;
    saveError.value = null;
    fieldError.value = null;
    try {
      const res = await client.updateAgentDraft({ id: agentId, config: JSON.parse(body) });
      if (res.agent) {
        const next = stateOf(res.agent);
        track(next);
        if (!next.draft.tools.length && config.value.tools.length) {
          config.value = { ...config.value, tools: [] };
        }
      }
      saved = body;
      leaveBlocked = false;
      return true;
    } catch (e) {
      saveError.value = errorMessage(e, 'error.save_draft');
      fieldError.value = fieldErrorOf(e, saveError.value.message);
      return false;
    } finally {
      saving.value = false;
      dirty.value = wireBody() !== saved;
      if (dirty.value && !saveError.value && !timer) {
        schedule();
      }
    }
  }

  async function save(): Promise<boolean> {
    if (!state.value) {
      return false;
    }
    clearTimeout(timer);
    timer = undefined;
    if (promptTooLong(config.value)) {
      return false;
    }
    let busy = inflight;
    while (busy) {
      await busy;
      busy = inflight;
    }
    const next = wireBody();
    if (next === saved) {
      dirty.value = false;
      return true;
    }
    const run = send(next).finally(() => {
      inflight = null;
    });
    inflight = run;
    return run;
  }

  watch(config, () => {
    if (wireBody() === saved) {
      fieldError.value = null;
      saveError.value = null;
      dirty.value = false;
      return;
    }
    dirty.value = true;
    fieldError.value = null;
    publishError.value = null;
    schedule();
  }, { deep: true });

  async function publish() {
    if (!state.value || publishing.value) {
      return null;
    }
    publishing.value = true;
    publishError.value = null;
    if (!(await save())) {
      publishError.value = saveError.value;
      publishing.value = false;
      return null;
    }
    try {
      const res = await client.publishAgent({ id: agentId });
      if (res.agent) {
        const next = stateOf(res.agent);
        track(next);
        saved = JSON.stringify(toWire(next.draft));
        dirty.value = wireBody() !== saved;
        if (dirty.value) {
          schedule();
        }
      }
      if (res.version?.config) {
        live.value = fromWire(res.version.config);
      }
      return { created: res.created, version: res.version?.version ?? 0 };
    } catch (e) {
      publishError.value = errorMessage(e, 'error.publish_agent');
      fieldError.value = fieldErrorOf(e, publishError.value.message);
      return null;
    } finally {
      publishing.value = false;
    }
  }

  function warnUnload(event: BeforeUnloadEvent) {
    if (dirty.value || saving.value) {
      event.preventDefault();
    }
  }

  async function leaveGuard() {
    if (!dirty.value && !saving.value) {
      return true;
    }
    if (leaveBlocked || await save()) {
      return true;
    }
    leaveBlocked = true;
    toast.push('info', t('configure.leave_first'));
    return false;
  }

  onBeforeUnmount(() => {
    if (!dirty.value) {
      return;
    }
    void save().then((ok) => {
      if (!ok && saveError.value) {
        toast.push('error', saveError.value.message);
      }
    });
  });

  return { config, state, live, limits, diff, dirty, saving, publishing, loadError, saveError, fieldError, publishError, load, save, publish, warnUnload, leaveGuard };
}
