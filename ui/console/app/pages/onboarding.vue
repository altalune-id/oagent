<script setup lang="ts">
import AppButton from '#base/components/ui/AppButton.vue';
import ErrorText from '#base/components/ui/ErrorText.vue';
import LoadError from '#base/components/ui/LoadError.vue';
import { useDates } from '#base/composables/useDates';
import { useLanding } from '~/components/layout/useLanding';
import OrgFields from '~/components/org/create/OrgFields.vue';
import { useMyInvites } from '~/components/org/onboarding/useMyInvites';
import { useOnboarding } from '~/components/org/onboarding/useOnboarding';
import { useAuthStore } from '~/stores/auth';
import { useOrgsStore } from '~/stores/orgs';

const { t } = useI18n();
const orgs = useOrgsStore();
const auth = useAuthStore();
const { resolve } = useLanding();
const { name, slug, busy, error, fieldErrors, submit } = useOnboarding();
const { items, error: invitesError, accepting, acceptError, load: loadInvites, accept, roleLabel } = useMyInvites();
const { date } = useDates();

await Promise.all([orgs.ensureLoaded(), auth.load()]);

if (!orgs.error && orgs.items.length > 0) {
  await navigateTo(await resolve(), { replace: true });
} else if (!orgs.error) {
  await loadInvites();
  if (!invitesError.value && items.value.length === 0 && auth.me?.orgCreation !== true) {
    await navigateTo('/orgs', { replace: true });
  }
}

useHead({ title: () => `${t('onboarding.title')} · OAgent` });
</script>

<template>
  <main class="mx-auto w-full max-w-lg px-4 py-8 sm:px-6 sm:py-16">
    <LoadError v-if="orgs.error" :error="orgs.error" :busy="orgs.loading" :retry-label="t('common.retry')" @retry="orgs.load()" />
    <div v-else class="flex flex-col gap-6">
      <LoadError v-if="invitesError" :error="invitesError" :busy="false" :retry-label="t('common.retry')" @retry="loadInvites()" />
      <section v-if="items.length > 0" aria-labelledby="invites-title" class="flex flex-col gap-4 rounded-box border border-base-300 bg-base-100 p-6">
        <div class="flex flex-col gap-3">
          <Icon name="lucide:mail-open" size="24" class="shrink-0" aria-hidden="true" />
          <h1 id="invites-title" class="text-xl font-semibold">
            {{ t('onboarding.invites_title') }}
          </h1>
          <p class="text-ui text-base-content/70">
            {{ t('onboarding.invites_body') }}
          </p>
        </div>
        <ul class="flex flex-col divide-y divide-base-300">
          <li v-for="inv in items" :key="inv.id" class="flex items-center justify-between gap-4 py-3">
            <div class="flex min-w-0 flex-col gap-0.5">
              <p class="font-medium">
                {{ inv.orgName }}
              </p>
              <p class="text-ui text-base-content/70">
                {{ roleLabel(inv) }}<template v-if="inv.inviterName">
                  · {{ t('onboarding.invited_by', { name: inv.inviterName }) }}
                </template>
              </p>
              <p class="text-xs text-base-content/70">
                {{ t('onboarding.invite_expires', { date: date(inv.expiresAt) }) }}
              </p>
            </div>
            <AppButton size="sm" :busy="accepting === inv.id" :disabled="accepting !== ''" :aria-label="t('onboarding.accept_aria', { org: inv.orgName })" @click="accept(inv.id)">
              {{ accepting === inv.id ? t('onboarding.accepting') : t('onboarding.accept') }}
            </AppButton>
          </li>
        </ul>
        <ErrorText :error="acceptError" />
      </section>
      <form v-if="auth.me?.orgCreation === true" novalidate class="flex flex-col gap-4 rounded-box border border-base-300 bg-base-100 p-6" @submit.prevent="submit()">
        <div class="flex flex-col gap-3">
          <h2 v-if="items.length > 0" class="text-lg font-semibold">
            {{ t('onboarding.create_instead') }}
          </h2>
          <template v-else>
            <Icon name="lucide:building-2" size="24" class="shrink-0" aria-hidden="true" />
            <h1 class="text-xl font-semibold">
              {{ t('onboarding.title') }}
            </h1>
            <p class="text-ui text-base-content/70">
              {{ t('onboarding.body') }}
            </p>
          </template>
        </div>
        <OrgFields v-model:name="name" v-model:slug="slug" :field-errors="fieldErrors" :busy="busy" />
        <p class="text-xs text-base-content/70">
          {{ t('onboarding.project_note') }}
        </p>
        <ErrorText :error="error" />
        <AppButton type="submit" size="sm" class="w-full" :busy="busy" :disabled="!name.trim()">
          {{ busy ? t('common.creating') : t('onboarding.submit') }}
        </AppButton>
      </form>
    </div>
  </main>
</template>
