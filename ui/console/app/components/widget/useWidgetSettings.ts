import type { ShownError } from '#base/lib/apperror/message';
import { create } from '@bufbuild/protobuf';
import { useToast } from '#base/components/ui/toast';
import { useValidation } from '#base/composables/useValidation';
import { errorCode } from '#base/lib/apperror/message';
import { UpdateWidgetRequestSchema } from '#gen/widget/v1/widget_pb';
import { useWidgetsStore } from '~/stores/widgets';
import { capFrom, formFrom, toSettings } from './widgetForm';

const staleCode = 'WGT008';

const hexColor = /^#[\da-f]{6}$/i;

export const serverFields = {
  fields: ['name', 'allowed_origins', 'daily_run_cap'],
  codes: { WGT004: 'allowed_origins' },
};

// useWidgetSettings is the one form over every setting of the loaded widget.
export function useWidgetSettings(agentId: string) {
  const { t } = useI18n();
  const store = useWidgetsStore();
  const toast = useToast();
  const validation = useValidation(UpdateWidgetRequestSchema, serverFields);

  const form = ref(formFrom(store.widget!));
  const saved = ref(JSON.stringify(toSettings(form.value)));
  const dirty = computed(() => JSON.stringify(toSettings(form.value)) !== saved.value);
  const stale = ref(false);
  const busy = ref(false);
  const formError = ref<ShownError | null>(null);
  const own = ref<Record<string, string>>({});
  const errors = computed<Record<string, string>>(() => ({ ...validation.errors.value, ...own.value }));

  function reset() {
    form.value = formFrom(store.widget!);
    saved.value = JSON.stringify(toSettings(form.value));
    own.value = {};
    formError.value = null;
    validation.clear();
  }

  function ownErrors(): Record<string, string> {
    const f = form.value;
    const out: Record<string, string> = {};
    if (!f.allowAnonymous && !f.allowSigned) {
      out.who = t('widget.who_required');
    }
    if (f.allowAnonymous && capFrom(f.cap) === undefined) {
      out.daily_run_cap = t('widget.cap_required');
    }
    if ([...Object.values(f.light), ...Object.values(f.dark)].some(color => !hexColor.test(color))) {
      out.color = t('widget.color_invalid');
    }
    return out;
  }

  async function save() {
    formError.value = null;
    own.value = ownErrors();
    const settings = toSettings(form.value);
    if (Object.keys(own.value).length > 0) {
      return;
    }
    if (!validation.check(create(UpdateWidgetRequestSchema, { ...settings, id: store.widget!.id }))) {
      formError.value = validation.formError.value;
      return;
    }
    busy.value = true;
    try {
      await store.save(settings);
      reset();
      toast.push('success', t('widget.saved'));
    } catch (e) {
      if (errorCode(e) === staleCode) {
        stale.value = true;
      } else {
        formError.value = validation.fromServer(e, 'error.save_widget');
      }
    } finally {
      busy.value = false;
    }
  }

  async function reload() {
    await store.load(agentId);
    if (!store.error && store.widget) {
      reset();
      stale.value = false;
    }
  }

  return { form, dirty, stale, busy, errors, formError, save, reload, reset };
}
