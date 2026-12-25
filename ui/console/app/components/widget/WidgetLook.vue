<script setup lang="ts">
import type { ColorKey, TextLocale, WidgetForm } from './widgetForm';
import FieldError from '#base/components/ui/FieldError.vue';
import FormField from '#base/components/ui/FormField.vue';
import Section from '#base/components/ui/Section.vue';
import { WidgetFont, WidgetLayout, WidgetSide } from '#gen/widget/v1/widget_pb';
import { contrastProblems, textLocales } from './widgetForm';

const { colorError = '' } = defineProps<{ colorError?: string }>();
const form = defineModel<WidgetForm>({ required: true });
const { t } = useI18n();
const uid = useId();

const layouts = [
  { value: WidgetLayout.BUBBLE, key: 'widget.layout_bubble' },
  { value: WidgetLayout.PANEL, key: 'widget.layout_panel' },
  { value: WidgetLayout.CONTAINER, key: 'widget.layout_container' },
  { value: WidgetLayout.PAGE, key: 'widget.layout_page' },
];
const sides = [{ value: WidgetSide.LEFT, key: 'widget.side_left' }, { value: WidgetSide.RIGHT, key: 'widget.side_right' }];
const schemes = ['light', 'dark'] as const;
const colors: ColorKey[] = ['accent', 'surface', 'text'];
const radii = computed(() => [...new Set([0, 8, 16, 24, form.value.radius])].sort((a, b) => a - b));
const locale = ref<TextLocale>('en-US');
const texts = computed(() => form.value.texts[locale.value]);

const faint = computed(() => schemes.flatMap(scheme => contrastProblems(form.value[scheme]).map(color => t(`widget.faint_${color}_${scheme}`))));
</script>

<template>
  <Section :title="t('widget.layout_title')">
    <div class="flex flex-wrap gap-x-6 gap-y-4">
      <fieldset class="flex min-w-0 flex-col gap-1">
        <legend class="pb-1 text-ui font-semibold">
          {{ t('widget.layout') }}
        </legend>
        <div class="join max-sm:join-vertical">
          <input v-for="o in layouts" :key="o.value" v-model="form.layout" type="radio" :name="`${uid}-layout`" :value="o.value" class="btn btn-sm join-item text-ui" :aria-label="t(o.key)">
        </div>
      </fieldset>
      <fieldset class="flex min-w-0 flex-col gap-1">
        <legend class="pb-1 text-ui font-semibold">
          {{ t('widget.side') }}
        </legend>
        <div class="join">
          <input v-for="o in sides" :key="o.value" v-model="form.side" type="radio" :name="`${uid}-side`" :value="o.value" class="btn btn-sm join-item text-ui" :aria-label="t(o.key)">
        </div>
      </fieldset>
    </div>
    <FormField :label="t('widget.launcher_text')" :hint="t('widget.launcher_text_hint')">
      <template #default="{ id, describedBy }">
        <input :id="id" v-model="form.launcherText" type="text" maxlength="24" class="input input-sm w-full text-ui" :aria-describedby="describedBy">
      </template>
    </FormField>
    <FormField :label="t('widget.logo_url')" :hint="t('widget.logo_url_hint')">
      <template #default="{ id, describedBy }">
        <input :id="id" v-model="form.logoUrl" type="url" maxlength="2048" class="input input-sm w-full text-ui" placeholder="https://" :aria-describedby="describedBy">
      </template>
    </FormField>
  </Section>

  <Section :title="t('widget.colors_title')" :description="t('widget.colors_hint')">
    <div class="grid gap-4 sm:grid-cols-3">
      <template v-for="scheme in schemes" :key="scheme">
        <FormField v-for="color in colors" :key="color" :label="t(`widget.color_${color}_${scheme}`)">
          <template #default="{ id }">
            <div class="flex items-center gap-2">
              <input v-model="form[scheme][color]" type="color" class="size-8 shrink-0 cursor-pointer rounded-field border border-base-300 bg-base-100 p-1" :aria-label="t('widget.color_picker', { label: t(`widget.color_${color}_${scheme}`) })">
              <input :id="id" v-model="form[scheme][color]" type="text" maxlength="7" spellcheck="false" class="input input-sm w-full font-mono text-xs" data-field="color">
            </div>
          </template>
        </FormField>
      </template>
    </div>
    <FieldError :id="`${uid}-color`" :message="colorError" />
    <p class="flex items-start gap-1.5 text-xs" role="status">
      <Icon :name="faint.length ? 'lucide:triangle-alert' : 'lucide:check'" size="14" class="shrink-0" :class="faint.length ? 'text-warning' : 'text-success'" aria-hidden="true" />
      <span>{{ faint.length ? t('widget.contrast_bad', { colors: faint.join(', ') }) : t('widget.contrast_ok') }}</span>
    </p>
    <div class="grid items-start gap-4 sm:grid-cols-2">
      <FormField :label="t('widget.radius')">
        <template #default="{ id }">
          <select :id="id" v-model="form.radius" class="select select-sm w-full text-ui">
            <option v-for="radius in radii" :key="radius" :value="radius">
              {{ t('widget.radius_px', { n: radius }) }}
            </option>
          </select>
        </template>
      </FormField>
      <FormField :label="t('widget.font')" :hint="t('widget.font_hint')">
        <template #default="{ id, describedBy }">
          <select :id="id" v-model="form.font" class="select select-sm w-full text-ui" :aria-describedby="describedBy">
            <option :value="WidgetFont.SITE">
              {{ t('widget.font_site') }}
            </option>
            <option :value="WidgetFont.SYSTEM">
              {{ t('widget.font_system') }}
            </option>
          </select>
        </template>
      </FormField>
    </div>
  </Section>

  <Section :title="t('widget.texts_title')" :description="t('widget.texts_hint')">
    <FormField :label="t('widget.texts_language')">
      <template #default="{ id }">
        <select :id="id" v-model="locale" class="select select-sm w-60 text-ui">
          <option v-for="code in textLocales" :key="code" :value="code">
            {{ t(`widget.language_${code}`) }}
          </option>
        </select>
      </template>
    </FormField>
    <FormField :label="t('widget.text_title')">
      <template #default="{ id }">
        <input :id="id" v-model="texts.title" type="text" maxlength="40" class="input input-sm w-full text-ui">
      </template>
    </FormField>
    <div class="grid gap-4 sm:grid-cols-2">
      <FormField :label="t('widget.text_greeting')">
        <template #default="{ id }">
          <input :id="id" v-model="texts.greeting" type="text" maxlength="80" class="input input-sm w-full text-ui">
        </template>
      </FormField>
      <FormField :label="t('widget.text_lead')">
        <template #default="{ id }">
          <input :id="id" v-model="texts.lead" type="text" maxlength="120" class="input input-sm w-full text-ui">
        </template>
      </FormField>
    </div>
    <fieldset class="flex flex-col gap-2">
      <legend class="pb-1 text-ui font-semibold">
        {{ t('widget.suggestions') }}
      </legend>
      <input v-for="(_, i) in texts.suggestions" :key="`${locale}-${i}`" v-model="texts.suggestions[i]" type="text" maxlength="80" class="input input-sm w-full text-ui" :aria-label="t('widget.suggestion_n', { n: i + 1 })">
    </fieldset>
  </Section>

  <Section :title="t('widget.links_title')" :description="t('widget.links_hint')">
    <div class="grid items-start gap-4 sm:grid-cols-2">
      <FormField :label="t('widget.privacy_url')" :hint="t('widget.privacy_url_hint')">
        <template #default="{ id, describedBy }">
          <input :id="id" v-model="form.privacyUrl" type="url" maxlength="2048" class="input input-sm w-full text-ui" placeholder="https://" :aria-describedby="describedBy">
        </template>
      </FormField>
      <FormField :label="t('widget.contact_url')" :hint="t('widget.contact_url_hint')">
        <template #default="{ id, describedBy }">
          <input :id="id" v-model="form.contactUrl" type="url" maxlength="2048" class="input input-sm w-full text-ui" placeholder="https:// / mailto:" :aria-describedby="describedBy">
        </template>
      </FormField>
      <FormField :label="t('widget.sign_in_url')" :hint="t('widget.sign_in_url_hint')">
        <template #default="{ id, describedBy }">
          <input :id="id" v-model="form.signInUrl" type="url" maxlength="2048" class="input input-sm w-full text-ui" placeholder="https://" :aria-describedby="describedBy">
        </template>
      </FormField>
    </div>
  </Section>
</template>
