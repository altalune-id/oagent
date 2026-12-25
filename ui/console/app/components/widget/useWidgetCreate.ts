import type { ShownError } from '#base/lib/apperror/message';
import { create } from '@bufbuild/protobuf';
import { useValidation } from '#base/composables/useValidation';
import { CreateWidgetRequestSchema } from '#gen/widget/v1/widget_pb';
import { useWidgetsStore } from '~/stores/widgets';
import { serverFields } from './useWidgetSettings';
import { capFrom, originsFrom } from './widgetForm';

// useWidgetCreate asks who can chat and where; the widget starts switched off with the recommended look.
export function useWidgetCreate(agent: { id: string, name: string }, costLimitCents: () => number | null) {
  const { t } = useI18n();
  const store = useWidgetsStore();
  const validation = useValidation(CreateWidgetRequestSchema, serverFields);

  const anonymous = ref(false);
  const signed = ref(false);
  const sites = ref('');
  // NOTE: empty leaves the number to the server.
  const cap = ref('');
  const busy = ref(false);
  const formError = ref<ShownError | null>(null);
  const own = ref<Record<string, string>>({});
  const errors = computed<Record<string, string>>(() => ({ ...validation.errors.value, ...own.value }));
  const blockedByCost = computed(() => anonymous.value && costLimitCents() === 0);

  async function submit(): Promise<boolean> {
    formError.value = null;
    validation.clear();
    const origins = originsFrom(sites.value);
    own.value = {
      ...(anonymous.value || signed.value ? {} : { who: t('widget.who_required') }),
      ...(origins.length > 0 ? {} : { allowed_origins: t('widget.sites_required') }),
      ...(anonymous.value && cap.value !== '' && capFrom(cap.value) === undefined ? { daily_run_cap: t('widget.cap_required') } : {}),
    };
    if (Object.keys(own.value).length > 0 || blockedByCost.value) {
      return false;
    }
    const request = {
      agentId: agent.id,
      name: agent.name,
      allowAnonymous: anonymous.value,
      allowSigned: signed.value,
      allowedOrigins: origins,
      dailyRunCap: anonymous.value ? capFrom(cap.value) : undefined,
    };
    if (!validation.check(create(CreateWidgetRequestSchema, request))) {
      formError.value = validation.formError.value;
      return false;
    }
    busy.value = true;
    try {
      await store.create(request);
      return true;
    } catch (e) {
      formError.value = validation.fromServer(e, 'error.create_widget');
      return false;
    } finally {
      busy.value = false;
    }
  }

  return { anonymous, signed, sites, cap, busy, errors, formError, blockedByCost, submit };
}
