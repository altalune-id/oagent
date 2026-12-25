<script setup lang="ts">
import type { InstallForm, InstallTarget } from './installSnippets';
import Section from '#base/components/ui/Section.vue';
import { WidgetLayout } from '#gen/widget/v1/widget_pb';
import { useWidgetsStore } from '~/stores/widgets';
import CodeSnippet from './CodeSnippet.vue';
import { anonymousSnippet, cspDirectives, installForms, mintSnippet, signedSnippet } from './installSnippets';

const { canEdit } = defineProps<{ canEdit: boolean }>();
const directLink = defineModel<boolean>('directLink', { required: true });
const { t } = useI18n();
const store = useWidgetsStore();
const { apiUrl } = useRuntimeConfig().public;
const chosen = ref<InstallForm>('script');

// NOTE: snippets follow what is saved, never unsaved edits.
const widget = computed(() => store.widget!);
const target = computed<InstallTarget>(() => ({
  base: store.server?.baseUrl ?? '',
  tokenUrl: new URL(`${(apiUrl || '/api').replace(/\/$/, '')}/v1/widget-tokens`, window.location.origin).href,
  widget: widget.value.id,
  scriptUrl: store.server?.scriptUrl ?? '',
  inElement: widget.value.effectiveConfig?.layout === WidgetLayout.CONTAINER,
}));
const framed = computed(() => chosen.value === 'page' || chosen.value === 'link');
const loaderForm = computed(() => (chosen.value === 'script' || chosen.value === 'frame' ? chosen.value : null));
const unavailable = computed(() => {
  if (chosen.value === 'link') {
    return store.server?.directLink ? '' : 'widget.install_no_link';
  }
  return chosen.value !== 'script' && !store.server?.pageEmbed ? 'widget.install_no_frame' : '';
});
const linkOff = computed(() => chosen.value === 'link' && !widget.value.directLink);
const csp = computed(() => cspDirectives(chosen.value));

function originOf(directive: string): string {
  const { base, scriptUrl } = target.value;
  return new URL(directive === 'script-src' && scriptUrl ? scriptUrl : base).origin;
}
</script>

<template>
  <div class="flex flex-col gap-4">
    <p v-if="!store.server?.baseUrl" role="note" class="alert alert-warning alert-soft text-start text-base-content text-ui">
      {{ t('widget.install_no_address') }}
    </p>
    <template v-else>
      <p v-if="!widget.enabled" role="note" class="alert alert-info alert-soft text-start text-base-content text-ui">
        {{ t('widget.install_off') }}
      </p>
      <Section :title="t('widget.install_title')">
        <div class="join max-sm:join-vertical" role="radiogroup" :aria-label="t('widget.install_forms')">
          <input v-for="form in installForms" :key="form" v-model="chosen" type="radio" name="install-form" class="btn btn-sm join-item text-ui" :value="form" :aria-label="t(`widget.install_${form}`)">
        </div>
        <p class="text-ui">
          {{ t(`widget.install_${chosen}_about`) }}
        </p>

        <label v-if="chosen === 'link' && !unavailable" class="label gap-2 text-ui text-base-content">
          <input v-model="directLink" type="checkbox" class="toggle toggle-sm" data-testid="direct-link" :disabled="!canEdit">
          <span>{{ t('widget.direct_link') }}</span>
        </label>

        <p v-if="unavailable" class="text-ui">
          {{ t(unavailable) }}
        </p>
        <p v-else-if="linkOff" class="text-ui text-base-content/70">
          {{ t('widget.install_link_off') }}
        </p>
        <template v-else>
          <p v-if="framed && !widget.allowAnonymous" role="note" class="alert alert-warning alert-soft text-start text-base-content text-ui">
            {{ t('widget.install_anonymous_off') }}
          </p>
          <p v-else-if="framed && widget.allowSigned" role="note" class="alert alert-info alert-soft text-start text-base-content text-ui">
            {{ t('widget.install_anonymous_only') }}
          </p>
          <CodeSnippet v-if="framed || widget.allowAnonymous" :code="anonymousSnippet(target, chosen)" :label="t(`widget.install_put_${chosen}`)" data-testid="snippet-anonymous" />
          <p v-if="chosen === 'link'" role="note" class="alert alert-warning alert-soft text-start text-base-content text-ui">
            {{ t('widget.install_link_open') }}
          </p>
        </template>
        <p v-if="chosen === 'page' || chosen === 'frame'" class="text-xs text-base-content/70">
          {{ t('widget.install_old_safari') }}
        </p>
        <details v-if="csp.length && !unavailable" class="collapse collapse-arrow rounded-box border border-base-300">
          <summary class="collapse-title min-h-0 py-2 text-ui">
            {{ t('widget.install_csp') }}
          </summary>
          <dl class="collapse-content grid grid-cols-[auto_minmax(0,1fr)] gap-x-4 gap-y-1 font-mono text-xs">
            <template v-for="directive in csp" :key="directive">
              <dt class="text-base-content/70">
                {{ directive }}
              </dt>
              <dd class="break-all">
                {{ originOf(directive) }}
              </dd>
            </template>
          </dl>
        </details>
      </Section>

      <Section v-if="widget.allowSigned && loaderForm && !unavailable" :title="t('widget.install_signed_title')" :description="t('widget.install_signed_hint')">
        <CodeSnippet :code="signedSnippet(target, loaderForm)" :label="t('widget.install_in_page')" data-testid="snippet-signed" />
        <CodeSnippet :code="mintSnippet(target)" :label="t('widget.install_on_server')" data-testid="snippet-mint" />
      </Section>
    </template>
  </div>
</template>
