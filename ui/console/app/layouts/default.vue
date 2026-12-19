<script setup lang="ts">
import { provide } from 'vue';
import { useTheme } from '#base/components/layout/useTheme';
import { copiedLabelKey } from '#base/components/ui/copy';
import ToastHost from '#base/components/ui/ToastHost.vue';
import AppNavbar from '~/components/layout/AppNavbar.vue';
import OrgCreateModal from '~/components/org/create/OrgCreateModal.vue';
import ProjectCreateModal from '~/components/project/create/ProjectCreateModal.vue';
import AssumeModal from '~/components/support/AssumeModal.vue';
import { useBannerOffset } from '~/components/support/bannerOffset';
import SupportBanner from '~/components/support/SupportBanner.vue';
import { useSupport } from '~/components/support/useSupport';
import { staticURL } from '~/lib/auth/urls';
import { useOrgsStore } from '~/stores/orgs';

const route = useRoute();
const { t, locale } = useI18n();
const orgs = useOrgsStore();
provide(copiedLabelKey, () => t('common.copied'));
onMounted(useTheme().init);

const { apiUrl } = useRuntimeConfig().public;

useHead({
  htmlAttrs: { lang: locale },
  bodyAttrs: { class: 'text-sm leading-[normal]' },
  link: [
    { key: 'icon', rel: 'icon', href: staticURL(apiUrl, 'favicon.ico'), sizes: 'any' },
    { rel: 'icon', type: 'image/png', sizes: '32x32', href: staticURL(apiUrl, 'favicon-32x32.png') },
    { rel: 'apple-touch-icon', href: staticURL(apiUrl, 'apple-touch-icon.png') },
  ],
});

const support = useSupport();
const banner = ref<{ $el: HTMLElement }>();
useBannerOffset(computed(() => banner.value?.$el));
const { active: visit, minutesLeft, exiting, exitError, renewOpen, reason: renewReason, busy: renewBusy, renewError, errors: renewErrors } = support;
watch(minutesLeft, (left) => {
  if (visit.value && left === 0) {
    void support.exit();
  }
});
const bannerLabels = computed(() => ({
  acting: t('support.acting'),
  mode: t('support.read_only'),
  reason: t('support.reason'),
  renew: t('support.renew'),
  exit: t('support.exit'),
}));
const renewLabels = computed(() => ({
  title: t('support.renew_title'),
  body: t('support.renew_body'),
  reason: t('support.reason'),
  required: t('support.required'),
  cancel: t('common.cancel'),
  submit: t('support.renew'),
}));

const orgId = computed(() => {
  const slug = route.params.org as string | undefined;
  return (slug ? orgs.bySlug(slug)?.id : '') ?? '';
});
</script>

<template>
  <div class="flex min-h-dvh flex-col bg-base-100 text-base-content">
    <template v-if="visit">
      <SupportBanner
        ref="banner"
        :org-name="visit.orgName"
        :reason="visit.reason"
        :time-left="t('support.time_left', { minutes: minutesLeft })"
        :labels="bannerLabels"
        :busy="exiting"
        :error="exitError"
        @renew="support.showRenew()"
        @exit="support.exit()"
      />
      <AssumeModal
        v-model:reason="renewReason"
        :open="renewOpen"
        :busy="renewBusy"
        :error="renewError"
        :reason-error="renewErrors.reason"
        :labels="renewLabels"
        @submit="support.renew()"
        @close="support.hideRenew()"
      />
    </template>
    <AppNavbar />
    <slot />
    <ToastHost :close-label="t('common.close')" />
    <OrgCreateModal />
    <ProjectCreateModal v-if="orgId" :org-id="orgId" />
  </div>
</template>
