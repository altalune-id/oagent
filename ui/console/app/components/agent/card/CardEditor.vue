<script setup lang="ts">
import type { FieldIssue } from '#base/lib/validation/violations';
import type { CardConfig } from '~/components/agent/configure/agentConfig';
import AppButton from '#base/components/ui/AppButton.vue';
import AppModal from '#base/components/ui/AppModal.vue';
import ConfirmModal from '#base/components/ui/ConfirmModal.vue';
import FieldError from '#base/components/ui/FieldError.vue';
import FormField from '#base/components/ui/FormField.vue';
import { useConfirm } from '#base/composables/useConfirm';
import { bindCard, cardIssues, cardLimits, listValues } from './card';
import { cardFrom, describePick, emptyField, formOf } from './cardForm';
import CardPreview from './CardPreview.vue';
import PathInput from './PathInput.vue';

const { toolName, everyone, card = undefined, serverError = null, disabled = false } = defineProps<{
  toolName: string,
  everyone: boolean,
  card?: CardConfig,
  serverError?: { field: string, message: string } | null,
  disabled?: boolean,
}>();
const emit = defineEmits<{ apply: [card: CardConfig], close: [] }>();
const { t } = useI18n();
const uid = useId();

const layouts = ['detail', 'list', 'table'] as const;
const kinds = ['text', 'date', 'badge', 'number', 'money'] as const;

const form = ref(formOf(card));
// SECURITY: a sample may hold real data, so it lives here only and leaves with the dialog.
const sample = ref('');
const tried = ref(false);

const next = computed(() => cardFrom(form.value));
const issues = computed(() => (tried.value ? cardIssues(next.value) : {}));
const list = computed(() => form.value.layout !== 'detail');
const found = computed(() => listValues(sample.value, form.value.rows));
const rowValues = computed(() => (list.value ? found.value.rowValues : found.value.values));
const preview = computed(() => bindCard(next.value, sample.value));

function message(issue: FieldIssue | undefined) {
  if (!issue) {
    return '';
  }
  return t(`validation.${issue.reason}`, issue.param ? (issue.reason === 'too_short' ? { min: issue.param } : { max: issue.param }) : {});
}

// serverSays is the server's refusal where it names this part; it names no row, so fields and links show it as a whole.
function serverSays(part: string) {
  return serverError && (serverError.field === part || serverError.field.startsWith(`${part}.`)) ? serverError.message : '';
}

const said = (at: string, part = at) => message(issues.value[at]) || serverSays(part);

// NOTE: the sample is not part of the card, so dropping it asks nothing.
const discarding = useConfirm<boolean>(async () => emit('close'), 'card.refused');
const saved = JSON.stringify(cardFrom(formOf(card)));
const sampleError = computed(() => {
  if (!sample.value.trim() || found.value.readable) {
    return '';
  }
  return t(found.value.tooBig ? 'card.sample_too_big' : 'card.sample_unreadable');
});

function close() {
  if (disabled || JSON.stringify(next.value) === saved) {
    emit('close');
  } else {
    discarding.ask(true);
  }
}

function apply() {
  tried.value = true;
  if (!Object.keys(cardIssues(next.value)).length) {
    emit('apply', next.value);
  }
}
</script>

<template>
  <AppModal open :title="t('card.editor_title', { tool: toolName })" wide sticky-footer @close="close">
    <div class="flex flex-col gap-4 text-ui">
      <p>{{ t(everyone ? 'card.who_all' : 'card.who_signed') }}</p>
      <p v-if="serverError" role="alert" class="alert alert-error alert-soft text-start text-base-content text-ui">
        {{ serverError.message }}
      </p>

      <!-- NOTE: stacked, the sample comes first; side by side it sits beside the form, above the preview. -->
      <div class="grid items-start gap-4 lg:grid-cols-2 lg:grid-rows-[auto_1fr]">
        <FormField class="lg:col-start-2 lg:row-start-1" :label="t('card.sample')" :hint="t('card.sample_hint')" :error="sampleError">
          <template #default="{ id, describedBy, invalid }">
            <textarea :id="id" v-model="sample" rows="4" class="textarea w-full font-mono text-ui" :class="{ 'textarea-error': invalid }" spellcheck="false" autocomplete="off" data-testid="card-sample" :aria-describedby="describedBy" />
          </template>
        </FormField>

        <div class="flex min-w-0 flex-col gap-4 lg:col-start-1 lg:row-span-2 lg:row-start-1">
          <fieldset class="flex flex-col gap-1" :disabled="disabled">
            <legend class="font-semibold">
              {{ t('card.layout') }}
            </legend>
            <div class="join">
              <input v-for="o in layouts" :key="o" v-model="form.layout" type="radio" :name="`${uid}-layout`" class="btn btn-sm join-item text-ui" :value="o" :data-testid="`layout-${o}`" :aria-label="t(`card.layout_${o}`)">
            </div>
            <p class="text-xs text-base-content/70">
              {{ t(`card.layout_${form.layout}_hint`) }}
            </p>
          </fieldset>

          <div class="flex flex-col gap-2">
            <div class="flex flex-wrap gap-4">
              <label v-for="o in (['fixed', 'result'] as const)" :key="o" class="flex items-center gap-2">
                <input v-model="form.titleFrom" type="radio" :name="`${uid}-title`" class="radio radio-sm" :value="o" :data-testid="`title-${o}`" :disabled="disabled">
                {{ t(`card.title_${o}`) }}
              </label>
            </div>
            <FormField v-if="form.titleFrom === 'fixed'" :label="t('card.title')" :error="said('title')">
              <template #default="{ id, invalid }">
                <input :id="id" v-model="form.title" type="text" class="input input-sm w-full text-ui" :class="{ 'input-error': invalid }" :maxlength="cardLimits.title" data-testid="card-title" :disabled="disabled">
              </template>
            </FormField>
            <PathInput v-else v-model="form.titlePath" :label="t('card.title')" testid="title" :values="found.values" :error="said('titlePath', 'title_path')" :disabled="disabled" />
          </div>

          <div v-if="list" class="grid items-start gap-3 sm:grid-cols-2 lg:grid-cols-1">
            <PathInput v-model="form.rows" :label="t('card.rows')" :hint="t('card.rows_hint')" testid="rows" :values="found.arrays" :error="said('rows')" :disabled="disabled" />
            <PathInput v-model="form.rowName" :label="t('card.row_name')" testid="row-name" :values="found.rowValues" :error="said('rowName', 'row_name')" :disabled="disabled" />
            <FormField class="sm:col-span-2 lg:col-span-1" :label="t('card.empty')" :error="said('empty')">
              <template #default="{ id, invalid }">
                <input :id="id" v-model="form.empty" type="text" class="input input-sm w-full text-ui" :class="{ 'input-error': invalid }" :maxlength="cardLimits.empty" data-testid="card-empty" :disabled="disabled">
              </template>
            </FormField>
          </div>

          <section class="flex flex-col gap-2" data-testid="card-fields">
            <h3 class="font-semibold">
              {{ t('card.fields') }}
            </h3>
            <p v-if="list && found.readable && !found.rowValues.length" class="text-xs text-base-content/70">
              {{ t('card.rows_first') }}
            </p>
            <FieldError :id="`${uid}-fields-error`" :message="said('fields')" />
            <div v-for="(f, i) in form.fields" :key="i" class="flex flex-col gap-2 rounded-box border border-base-300 p-3">
              <div class="grid items-start gap-3 sm:grid-cols-2 lg:grid-cols-1">
                <PathInput v-model="f.path" :label="t('card.value')" :testid="`field-${i}`" :values="rowValues" :error="message(issues[`fields[${i}].path`])" :disabled="disabled" @pick="describePick(f, $event)" />
                <FormField :label="t('card.label')" :error="message(issues[`fields[${i}].label`])">
                  <template #default="{ id, invalid }">
                    <input :id="id" v-model="f.label" type="text" class="input input-sm w-full text-ui" :class="{ 'input-error': invalid }" :maxlength="cardLimits.fieldLabel" :data-testid="`field-${i}-label`" :disabled="disabled">
                  </template>
                </FormField>
                <FormField :label="t('card.kind')" :error="message(issues[`fields[${i}].kind`])">
                  <template #default="{ id }">
                    <select :id="id" v-model="f.kind" class="select select-sm w-full text-ui" :data-testid="`field-${i}-kind`" :disabled="disabled">
                      <option v-for="k in kinds" :key="k" :value="k">
                        {{ t(`card.kind_${k}`) }}
                      </option>
                    </select>
                  </template>
                </FormField>
                <template v-if="f.kind === 'money'">
                  <FormField :label="t('card.currency')" :hint="t('card.currency_hint')" :error="message(issues[`fields[${i}].currency`])">
                    <template #default="{ id, describedBy, invalid }">
                      <input :id="id" v-model="f.currency" type="text" class="input input-sm w-full text-ui uppercase" :class="{ 'input-error': invalid }" maxlength="3" :data-testid="`field-${i}-currency`" :disabled="disabled" :aria-describedby="describedBy">
                    </template>
                  </FormField>
                  <PathInput v-model="f.currencyPath" :label="t('card.currency_from')" :testid="`field-${i}-currency-from`" :values="rowValues" :error="message(issues[`fields[${i}].currencyPath`])" :disabled="disabled" />
                </template>
              </div>
              <AppButton v-if="form.fields.length > 1" variant="plain" size="xs" class="self-end" :disabled="disabled" :data-testid="`field-${i}-remove`" @click="form.fields.splice(i, 1)">
                {{ t('card.remove_field') }}
              </AppButton>
            </div>
            <AppButton variant="neutral" soft size="sm" class="self-start" :disabled="disabled || form.fields.length >= cardLimits.fields" data-testid="add-field" @click="form.fields.push(emptyField())">
              {{ t('card.add_field') }}
            </AppButton>
          </section>

          <section class="flex flex-col gap-2" data-testid="card-links">
            <h3 class="font-semibold">
              {{ t('card.links') }}
            </h3>
            <p class="text-xs text-base-content/70">
              {{ t('card.links_hint') }}
            </p>
            <FieldError :id="`${uid}-links-error`" :message="said('actions')" />
            <div v-for="(a, i) in form.actions" :key="i" class="flex flex-col gap-2 rounded-box border border-base-300 p-3">
              <div class="grid items-start gap-3 sm:grid-cols-2 lg:grid-cols-1">
                <PathInput v-model="a.path" :label="t('card.link_value')" :testid="`link-${i}`" :values="found.values" :error="message(issues[`actions[${i}].path`])" :disabled="disabled" />
                <FormField :label="t('card.link_label')" :error="message(issues[`actions[${i}].label`])">
                  <template #default="{ id, invalid }">
                    <input :id="id" v-model="a.label" type="text" class="input input-sm w-full text-ui" :class="{ 'input-error': invalid }" :maxlength="cardLimits.linkLabel" :data-testid="`link-${i}-label`" :disabled="disabled">
                  </template>
                </FormField>
                <FormField class="sm:col-span-2 lg:col-span-1" :label="t('card.hosts')" :hint="t('card.hosts_hint')" :error="message(issues[`actions[${i}].hosts`])">
                  <template #default="{ id, describedBy, invalid }">
                    <input :id="id" v-model="a.hosts" type="text" class="input input-sm w-full font-mono text-xs" :class="{ 'input-error': invalid }" spellcheck="false" :data-testid="`link-${i}-hosts`" :disabled="disabled" :aria-describedby="describedBy">
                  </template>
                </FormField>
              </div>
              <AppButton variant="plain" size="xs" class="self-end" :disabled="disabled" :data-testid="`link-${i}-remove`" @click="form.actions.splice(i, 1)">
                {{ t('card.remove_link') }}
              </AppButton>
            </div>
            <AppButton variant="neutral" soft size="sm" class="self-start" :disabled="disabled || form.actions.length >= cardLimits.links" data-testid="add-link" @click="form.actions.push({ label: '', path: '', hosts: '' })">
              {{ t('card.add_link') }}
            </AppButton>
          </section>
        </div>

        <section class="flex min-w-0 flex-col gap-2 lg:sticky lg:top-0 lg:col-start-2 lg:row-start-2" aria-live="polite">
          <h3 class="font-semibold">
            {{ t('card.preview') }}
          </h3>
          <CardPreview v-if="preview" :card="preview" />
          <p v-else class="text-base-content/70">
            {{ t(found.readable ? 'card.preview_none' : 'card.preview_needs_sample') }}
          </p>
        </section>
      </div>
    </div>
    <template #footer>
      <AppButton variant="plain" size="sm" data-testid="card-cancel" @click="close">
        {{ t(disabled ? 'card.close' : 'card.cancel') }}
      </AppButton>
      <AppButton v-if="!disabled" size="sm" data-testid="card-apply" @click="apply">
        {{ t('card.apply') }}
      </AppButton>
    </template>
  </AppModal>
  <ConfirmModal :handle="discarding" :title="t('card.discard_title')" :body="t('card.discard_body')" :confirm-label="t('card.discard')" :cancel-label="t('card.keep_editing')" />
</template>
