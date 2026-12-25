<script setup lang="ts">
import type { WidgetForm } from './widgetForm';
import Section from '#base/components/ui/Section.vue';
import { WidgetLayout } from '#gen/widget/v1/widget_pb';
import { useCan } from '~/composables/useCan';
import { useWidgetsStore } from '~/stores/widgets';
import { memoryStorage, previewConfig, previewFetch, previewProblems } from './preview';
import { textLocales } from './widgetForm';

interface Handle { destroy: () => void; setConfig: (o: object) => void; }
type Host = Window & { oagentWidget?: { init: (o: object) => Handle } };

const { form, published } = defineProps<{ form: WidgetForm, published: boolean }>();
const { t, locale: consoleLocale } = useI18n();
const store = useWidgetsStore();
const { $widgetClient: client } = useNuxtApp();
const canRun = useCan('run:create');
// NOTE: the server would refuse the session or the turn, so say why up front instead of letting a send fail.
const blocked = computed(() => {
  if (!canRun.value) {
    return 'widget.preview_no_run';
  }
  if (store.server?.canSwitchOn === false) {
    return 'widget.cannot_switch_on_why';
  }
  return published ? '' : 'widget.preview_not_published';
});
const id = store.widget!.id;
const { apiUrl } = useRuntimeConfig().public;
const base = new URL((apiUrl || '/api').replace(/\/api\/?$/, '') || '/', window.location.origin).href.replace(/\/$/, '');

const size = ref<'phone' | 'desktop'>('phone');
const scheme = ref<'light' | 'dark'>('light');
const language = ref<string>(textLocales.find(l => l === consoleLocale.value) ?? textLocales[0]);
const frame = ref<HTMLIFrameElement | null>(null);
const ready = ref(false);

const problems = computed(() => previewProblems(form));
// NOTE: the last look without a refused value.
const shown = ref(previewConfig(form));
const storage = memoryStorage();
let handle: Handle | undefined;
let timer: ReturnType<typeof setTimeout> | undefined;

async function token() {
  return (await client.createPreviewSession({ id })).token;
}

// NOTE: with sending off the frame gets the anonymous look, which asks the server for nothing until a send, and the frame takes no input.
const answer = () => ({ enabled: true, anonymous: !!blocked.value, signed: !blocked.value, config: shown.value });

function mountWidget() {
  const doc = frame.value!.contentDocument!;
  const host = frame.value!.contentWindow as Host;
  handle?.destroy();
  doc.body.querySelector('[data-preview-target]')?.remove();
  let target: HTMLElement | undefined;
  if (form.layout === WidgetLayout.CONTAINER) {
    target = doc.createElement('div');
    target.dataset.previewTarget = '';
    target.style.height = '100vh';
    doc.body.append(target);
  }
  handle = host.oagentWidget?.init({
    widget: id,
    baseUrl: base,
    storage,
    target,
    open: true,
    scheme: scheme.value,
    locale: language.value,
    fetch: previewFetch(base, id, answer, (input, init) => host.fetch(input, init)),
    ...(blocked.value ? {} : { getToken: token }),
  });
}

// NOTE: the widget reads its config once, so a new look is a new instance; the shared storage keeps the chat.
// shortcut: an edit while a reply streams cuts it off; hold the remount if people hit that.
function schedule() {
  clearTimeout(timer);
  timer = setTimeout(mountWidget, 300);
}

// NOTE: some browsers swap the blank document after insertion, so this runs on mount and on every load.
function boot() {
  // NOTE: a frame outside the page has no document.
  const doc = frame.value?.contentDocument;
  if (!doc || doc.querySelector('script[data-preview-bundle]')) {
    return;
  }
  clearTimeout(timer);
  handle?.destroy();
  handle = undefined;
  ready.value = false;
  doc.body.style.margin = '0';
  doc.body.style.fontFamily = window.getComputedStyle(document.body).fontFamily;
  const script = doc.createElement('script');
  script.dataset.previewBundle = '';
  script.setAttribute('src', `${base}/widget/v1/inline.js`);
  script.addEventListener('load', () => {
    if (frame.value?.contentDocument !== doc) {
      return;
    }
    ready.value = true;
    schedule();
  });
  doc.head.append(script);
}

watch(() => JSON.stringify(previewConfig(form)), () => {
  if (problems.value.length === 0) {
    shown.value = previewConfig(form);
    if (ready.value) {
      schedule();
    }
  }
});
watch(blocked, () => {
  if (ready.value) {
    schedule();
  }
});
watch([scheme, language], () => handle?.setConfig({ scheme: scheme.value, locale: language.value }));
// NOTE: the first load fires during insertion, before there is a ref.
onMounted(boot);
onBeforeUnmount(() => {
  clearTimeout(timer);
  handle?.destroy();
});
</script>

<template>
  <Section :title="t('widget.preview_title')" :description="t('widget.preview_hint')">
    <div class="flex flex-wrap items-center gap-3">
      <div class="join" role="radiogroup" :aria-label="t('widget.preview_size')">
        <input v-for="o in (['phone', 'desktop'] as const)" :key="o" v-model="size" type="radio" name="preview-size" class="btn btn-sm join-item text-ui" :value="o" :aria-label="t(`widget.preview_${o}`)">
      </div>
      <div class="join" role="radiogroup" :aria-label="t('widget.preview_scheme')">
        <input v-for="o in (['light', 'dark'] as const)" :key="o" v-model="scheme" type="radio" name="preview-scheme" class="btn btn-sm join-item text-ui" :value="o" :aria-label="t(`widget.preview_${o}`)">
      </div>
      <select v-model="language" class="select select-sm w-44 text-ui" :aria-label="t('widget.texts_language')">
        <option v-for="code in textLocales" :key="code" :value="code">
          {{ t(`widget.language_${code}`) }}
        </option>
      </select>
    </div>
    <p v-if="blocked" role="note" class="alert alert-info alert-soft text-start text-base-content text-ui">
      {{ t(blocked) }}
    </p>
    <p v-if="problems.length" role="status" class="alert alert-warning alert-soft text-start text-base-content text-ui">
      {{ t('widget.preview_invalid', { fields: problems.map(field => t(`widget.preview_field_${field}`)).join(', ') }) }}
    </p>
    <div class="overflow-x-auto rounded-box border border-base-300 bg-base-200">
      <iframe ref="frame" :title="t('widget.preview_title')" class="mx-auto block h-[640px]" :class="size === 'phone' ? 'w-full max-w-[390px]' : 'w-full min-w-[640px]'" :inert="!!blocked || undefined" @load="boot" />
    </div>
  </Section>
</template>
