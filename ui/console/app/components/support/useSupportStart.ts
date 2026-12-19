import type { ShownError } from '#base/lib/apperror/message';
import { create } from '@bufbuild/protobuf';
import { useValidation } from '#base/composables/useValidation';
import { StartSupportRequestSchema } from '#gen/admin/v1/admin_pb';
import { useAuthStore } from '~/stores/auth';
import { useOrgsStore } from '~/stores/orgs';

// useSupportStart runs the Assume organization dialog: a required reason, then a read-only support session in that org.
export function useSupportStart(orgId: string) {
  const auth = useAuthStore();
  const orgs = useOrgsStore();
  const { $adminClient: client } = useNuxtApp();
  const validation = useValidation(StartSupportRequestSchema, { fields: ['reason'] });
  const open = ref(false);
  const reason = ref('');
  const busy = ref(false);
  const error = ref<ShownError | null>(null);

  function show() {
    reason.value = '';
    error.value = null;
    validation.clear();
    open.value = true;
  }

  function hide() {
    if (!busy.value) {
      open.value = false;
    }
  }

  async function submit() {
    if (busy.value) {
      return;
    }
    const req = { orgId, reason: reason.value.trim() };
    if (!validation.check(create(StartSupportRequestSchema, req))) {
      error.value = validation.formError.value;
      return;
    }
    busy.value = true;
    error.value = null;
    try {
      const res = await client.startSupport(req);
      await auth.refresh();
      await orgs.load();
      open.value = false;
      await navigateTo(`/o/${res.support?.orgSlug ?? auth.me?.support?.orgSlug}`);
    } catch (e) {
      error.value = validation.fromServer(e, 'error.support_start');
    } finally {
      busy.value = false;
    }
  }

  return { open, reason, busy, error, errors: validation.errors, show, hide, submit };
}
