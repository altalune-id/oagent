import type { Ref } from 'vue';
import type { ShownError } from '#base/lib/apperror/message';
import type { LimitTarget } from '#gen/admin/v1/admin_pb';
import type { LimitOverride } from '~/stores/admin';
import { create } from '@bufbuild/protobuf';
import { useValidation } from '#base/composables/useValidation';
import { errorCode, errorMeta } from '#base/lib/apperror/message';
import { SetLimitRequestSchema } from '#gen/admin/v1/admin_pb';
import { useAdminStore } from '~/stores/admin';

export type LimitTargetKind = 'plan' | 'org' | 'user' | 'project';

export interface LimitPreset {
  kind: LimitTargetKind;
  subject: string;
  key: string;
  value: number;
}

const cases = { plan: 'plan', org: 'orgId', user: 'userId', project: 'projectId' } as const;
const subjectFields = ['target', 'target.plan', 'target.org_id', 'target.user_id', 'target.project_id'];

function target(kind: LimitTargetKind, subject: string): Pick<LimitTarget, 'target'> {
  return { target: { case: cases[kind], value: subject } };
}

// useLimitKeyLabel names a limit key for people, falling back to the key itself.
export function useLimitKeyLabel() {
  const { t, te } = useI18n();
  return (key: string) => {
    const k = `limits.key_${key.replaceAll('.', '_')}`;
    return te(k) ? t(k) : key;
  };
}

// useLimitEdit sets a plan value or an override for one limit key, or clears an override, then reloads the plan's limits; -1 is unlimited.
export function useLimitEdit(plan: Ref<string>) {
  const admin = useAdminStore();
  const { $adminClient: client } = useNuxtApp();
  const { t, te } = useI18n();
  const label = useLimitKeyLabel();
  const validation = useValidation(SetLimitRequestSchema, { fields: ['key', 'value', ...subjectFields] });
  const open = ref(false);
  const kind = ref<LimitTargetKind>('org');
  const subject = ref('');
  const key = ref('');
  const value = ref(0);
  const unlimited = ref(false);
  const busy = ref(false);
  const error = ref<ShownError | null>(null);
  const local = ref<Record<string, string>>({});
  const errors = computed<Record<string, string>>(() => ({ ...validation.errors.value, ...local.value }));
  const subjectError = computed(() => local.value.subject ?? subjectFields.map(f => validation.errors.value[f]).find(Boolean) ?? '');
  const keyOptions = computed(() => (kind.value === 'plan' ? admin.limits : admin.limits.filter(r => r.subjectKind === kind.value)));
  const ready = computed(() => !!subject.value.trim() && !!key.value);

  function setKind(next: LimitTargetKind) {
    kind.value = next;
    subject.value = '';
    key.value = '';
  }

  function show(preset?: LimitPreset) {
    kind.value = preset?.kind ?? 'org';
    subject.value = preset?.subject ?? '';
    key.value = preset?.key ?? '';
    unlimited.value = preset?.value === -1;
    value.value = preset && preset.value >= 0 ? preset.value : 0;
    error.value = null;
    local.value = {};
    validation.clear();
    open.value = true;
  }

  function hide() {
    if (!busy.value) {
      open.value = false;
    }
  }

  function refusal(e: unknown): boolean {
    if (errorCode(e) !== 'LIM002') {
      return false;
    }
    const meta = errorMeta(e);
    const specific = `apperror.LIM002_${meta.reason}`;
    local.value = { key: t(te(specific) ? specific : 'apperror.LIM002', { ...meta, key: label(meta.key ?? key.value) }) };
    return true;
  }

  async function submit() {
    if (busy.value) {
      return;
    }
    local.value = {};
    if (!subject.value.trim()) {
      local.value = { subject: t(`limits.choose_${kind.value}_error`) };
      return;
    }
    const amount = Math.trunc(Number(value.value) || 0);
    const req = { target: target(kind.value, subject.value.trim()), key: key.value, value: unlimited.value ? -1n : BigInt(amount) };
    const valid = validation.check(create(SetLimitRequestSchema, req));
    if (!unlimited.value && amount < 0) {
      local.value = { value: t('limits.value_min') };
    }
    if (!valid || local.value.value) {
      error.value = validation.formError.value;
      return;
    }
    busy.value = true;
    error.value = null;
    try {
      await client.setLimit(req);
      open.value = false;
      await admin.loadLimits(plan.value);
    } catch (e) {
      error.value = refusal(e) ? null : validation.fromServer(e, 'error.admin_set_limit');
    } finally {
      busy.value = false;
    }
  }

  async function clear(o: LimitOverride) {
    await client.clearLimit({ target: target(o.subjectKind as LimitTargetKind, o.subjectId), key: o.key });
    await admin.loadLimits(plan.value);
  }

  return { open, kind, subject, key, value, unlimited, busy, error, errors, subjectError, keyOptions, ready, setKind, show, hide, submit, clear };
}
