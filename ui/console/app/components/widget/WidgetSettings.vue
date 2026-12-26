<script setup lang="ts">
import AppButton from '#base/components/ui/AppButton.vue';
import ConfirmModal from '#base/components/ui/ConfirmModal.vue';
import ErrorText from '#base/components/ui/ErrorText.vue';
import PageHeader from '#base/components/ui/PageHeader.vue';
import { useToast } from '#base/components/ui/toast';
import { useConfirm } from '#base/composables/useConfirm';
import { useCan } from '~/composables/useCan';
import { useWidgetsStore } from '~/stores/widgets';
import { useWidgetSettings } from './useWidgetSettings';
import WidgetAccess from './WidgetAccess.vue';
import WidgetInstall from './WidgetInstall.vue';
import WidgetLook from './WidgetLook.vue';
import WidgetPreview from './WidgetPreview.vue';
import WidgetTools from './WidgetTools.vue';

const { agentId, configureLink, resets, unpublished = false, published = false } = defineProps<{ agentId: string, configureLink: string, resets: string, unpublished?: boolean, published?: boolean }>();
const { t } = useI18n();
const uid = useId();
const store = useWidgetsStore();
const toast = useToast();
const canEdit = useCan('widget:write');
const settings = useWidgetSettings(agentId);
const { form, dirty, stale, busy, errors, formError } = settings;

const tabs = ['access', 'look', 'install'] as const;
const tab = ref<(typeof tabs)[number]>('access');
const root = ref<HTMLElement | null>(null);
const cannotSwitchOn = computed(() => store.server?.canSwitchOn === false && !store.widget?.enabled);

const ending = useConfirm(async () => {
  await store.endSessions();
  settings.reset();
  toast.push('success', t('widget.sessions_ended'));
}, 'error.end_widget_sessions');

const removal = useConfirm(async () => {
  await store.remove();
  toast.push('success', t('widget.deleted'));
}, 'error.delete_widget');

async function save() {
  await settings.save();
  await nextTick();
  const field = Object.keys(errors.value)[0];
  if (!field) {
    return;
  }
  tab.value = field === 'color' ? 'look' : 'access';
  await nextTick();
  root.value?.querySelector<HTMLElement>(`[data-field="${field}"]`)?.focus();
}

void store.loadUsage();
</script>

<template>
  <div v-if="store.widget" class="@container">
    <div class="flex flex-col gap-4 @4xl:flex-row @4xl:items-start">
      <div ref="root" class="flex w-full max-w-3xl min-w-0 flex-col gap-4">
        <PageHeader :title="t('widget.title')" :description="t('widget.settings_subtitle')">
          <template #actions>
            <label class="label gap-2 text-ui text-base-content">
              <input v-model="form.enabled" type="checkbox" class="toggle toggle-sm" :disabled="!canEdit || (cannotSwitchOn && !form.enabled)">
              <span>{{ form.enabled ? t('widget.on') : t('widget.off') }}</span>
            </label>
            <AppButton v-if="canEdit" size="sm" :busy="busy" :disabled="!dirty" @click="save">
              {{ t('common.save') }}
            </AppButton>
          </template>
        </PageHeader>

        <div v-if="cannotSwitchOn" role="note" class="alert alert-warning alert-soft items-start text-start text-base-content text-ui">
          <Icon name="lucide:triangle-alert" size="16" class="mt-0.5 shrink-0" aria-hidden="true" />
          <div>
            <p class="font-semibold">
              {{ t('widget.cannot_switch_on') }}
            </p>
            <p>{{ t('widget.cannot_switch_on_why') }}</p>
          </div>
        </div>
        <div v-if="stale" role="alert" class="alert alert-warning alert-soft alert-vertical items-start text-base-content text-ui sm:alert-horizontal">
          <Icon name="lucide:triangle-alert" size="16" class="shrink-0" aria-hidden="true" />
          <span>{{ t('apperror.WGT008') }}</span>
          <AppButton variant="neutral" size="sm" @click="settings.reload()">
            {{ t('widget.reload') }}
          </AppButton>
        </div>
        <ErrorText :error="formError" />
        <ErrorText :error="store.error" />

        <div class="tabs tabs-border tabs-sm" role="radiogroup" :aria-label="t('widget.tabs')">
          <label v-for="name in tabs" :key="name" class="tab text-ui whitespace-nowrap" :class="tab === name ? 'tab-active' : 'text-base-content/70'">
            <input v-model="tab" type="radio" :name="`${uid}-tab`" :value="name">
            {{ t(`widget.tab_${name}`) }}
          </label>
        </div>

        <WidgetAccess
          v-if="tab === 'access'" v-model="form" :errors="errors" :usage="store.usage" :usage-error="store.usageError"
          :cost-limit-cents="store.costLimitCents" :configure-link="configureLink" :resets="resets" :can-edit="canEdit" :dirty="dirty"
          @end-sessions="ending.ask(true)" @remove="removal.ask(true)"
        >
          <template #tools>
            <WidgetTools :allow-anonymous="form.allowAnonymous" :allow-signed="form.allowSigned" :unpublished="unpublished" :configure-link="configureLink" />
          </template>
        </WidgetAccess>
        <WidgetInstall v-else-if="tab === 'install'" v-model:direct-link="form.directLink" :can-edit="canEdit" />
        <fieldset v-else class="flex min-w-0 flex-col gap-4" :disabled="!canEdit">
          <WidgetLook v-model="form" :color-error="errors.color" />
        </fieldset>

        <ConfirmModal
          :handle="ending" :title="t('widget.end_sessions_title')" :body="t('widget.end_sessions_confirm')"
          :confirm-label="t('widget.end_sessions')" :cancel-label="t('common.cancel')"
        />
        <ConfirmModal
          :handle="removal" :title="t('widget.delete_title')" :body="t('widget.delete_confirm')"
          :confirm-label="t('widget.delete')" :cancel-label="t('common.cancel')"
        />
      </div>
      <WidgetPreview v-show="tab !== 'install'" :form="form" :published="published" class="w-full max-w-3xl min-w-0 @4xl:sticky @4xl:top-4 @4xl:w-[26rem] @4xl:shrink-0" />
    </div>
  </div>
</template>
