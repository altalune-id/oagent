import type { ShownError } from '#base/lib/apperror/message';
import { create } from '@bufbuild/protobuf';
import { timestampMs } from '@bufbuild/protobuf/wkt';
import { useErrorMessage } from '#base/composables/useErrorMessage';
import { useValidation } from '#base/composables/useValidation';
import { RenewSupportRequestSchema } from '#gen/admin/v1/admin_pb';
import { useNow } from '~/composables/useNow';
import { useAuthStore } from '~/stores/auth';
import { useOrgsStore } from '~/stores/orgs';

// endedVisit reports whether this tab ended a support visit to the org with slug.
export function endedVisit(slug: string): boolean {
  return !!slug && useState('support-ended', () => '').value === slug;
}

// endSupport ends the live support session and reloads who the person is and their orgs; it needs no component, so route middleware may call it.
export async function endSupport() {
  const { $adminClient: client } = useNuxtApp();
  const auth = useAuthStore();
  const slug = auth.me?.support?.orgSlug ?? '';
  await client.exitSupport({});
  useState('support-ended', () => '').value = slug;
  await auth.refresh();
  await useOrgsStore().load();
}

// useSupport reads the live support session and renews or ends it; ending reloads who the person is and their orgs.
export function useSupport() {
  const auth = useAuthStore();
  const now = useNow();
  const { $adminClient: client } = useNuxtApp();
  const errorMessage = useErrorMessage();
  const validation = useValidation(RenewSupportRequestSchema, { fields: ['reason'] });

  const active = computed(() => auth.me?.support ?? null);
  const minutesLeft = computed(() => {
    const expires = active.value?.expiresAt;
    return expires ? Math.max(0, Math.ceil((timestampMs(expires) - Math.max(now.value.getTime(), Date.now())) / 60_000)) : 0;
  });

  const exiting = ref(false);
  const exitError = ref<ShownError | null>(null);
  const renewOpen = ref(false);
  const reason = ref('');
  const busy = ref(false);
  const renewError = ref<ShownError | null>(null);

  async function exit() {
    if (exiting.value) {
      return;
    }
    exiting.value = true;
    exitError.value = null;
    try {
      await endSupport();
      await navigateTo('/admin/orgs');
    } catch (e) {
      exitError.value = errorMessage(e, 'error.support_exit');
    } finally {
      exiting.value = false;
    }
  }

  function showRenew() {
    reason.value = '';
    renewError.value = null;
    validation.clear();
    renewOpen.value = true;
  }

  function hideRenew() {
    if (!busy.value) {
      renewOpen.value = false;
    }
  }

  async function renew() {
    if (busy.value) {
      return;
    }
    const req = { reason: reason.value.trim() };
    if (!validation.check(create(RenewSupportRequestSchema, req))) {
      renewError.value = validation.formError.value;
      return;
    }
    busy.value = true;
    renewError.value = null;
    try {
      await client.renewSupport(req);
      await auth.refresh();
      renewOpen.value = false;
    } catch (e) {
      renewError.value = validation.fromServer(e, 'error.support_renew');
    } finally {
      busy.value = false;
    }
  }

  return { active, minutesLeft, exiting, exitError, exit, renewOpen, reason, busy, renewError, errors: validation.errors, showRenew, hideRenew, renew };
}
