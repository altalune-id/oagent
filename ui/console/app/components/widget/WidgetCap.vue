<script setup lang="ts">
import FormField from '#base/components/ui/FormField.vue';
import { useUnits } from '~/composables/useUnits';
import { worstCaseCents } from './widgetForm';

const { error = '', costLimitCents, configureLink, resets, optional = false } = defineProps<{
  optional?: boolean,
  error?: string,
  costLimitCents: number | null,
  configureLink: string,
  resets: string,
}>();
const cap = defineModel<string>({ required: true });
const { t } = useI18n();
const { money } = useUnits();
const worst = computed(() => worstCaseCents(cap.value, costLimitCents ?? 0));
</script>

<template>
  <FormField :label="t('widget.cap_label')" :hint="t(optional ? 'widget.cap_hint_optional' : 'widget.cap_hint', { time: resets })" :error="error">
    <template #default="{ id, describedBy, invalid }">
      <input
        :id="id" v-model="cap" type="text" inputmode="numeric" maxlength="7" class="input input-sm w-40 text-ui tabular-nums"
        data-field="daily_run_cap" :aria-describedby="describedBy" :aria-invalid="invalid || undefined"
      >
    </template>
  </FormField>
  <dl v-if="costLimitCents" class="grid grid-cols-[auto_minmax(0,1fr)] gap-x-6 gap-y-2 text-ui">
    <dt class="text-base-content/70">
      {{ t('widget.cost_per_reply') }}
    </dt>
    <dd class="flex flex-wrap gap-x-3">
      <span class="tabular-nums">{{ money(costLimitCents) }}</span>
      <NuxtLink :to="configureLink" class="link">
        {{ t('widget.change_in_configure') }}
      </NuxtLink>
    </dd>
    <!-- NOTE: left empty on create the server picks the cap, so there is no number to show yet. -->
    <template v-if="!optional || cap !== ''">
      <dt class="text-base-content/70">
        {{ t('widget.cost_per_day') }}
      </dt>
      <dd class="font-semibold tabular-nums">
        {{ worst === null ? t('widget.cost_per_day_unset') : money(worst) }}
      </dd>
    </template>
  </dl>
  <div v-else-if="costLimitCents === 0" role="alert" class="alert alert-error alert-soft items-start text-start text-base-content text-ui">
    <Icon name="lucide:circle-alert" size="16" class="mt-0.5 shrink-0" aria-hidden="true" />
    <div>
      <p class="font-semibold">
        {{ t('widget.no_cost_limit_title') }}
      </p>
      <p>{{ t('widget.no_cost_limit_body') }}</p>
      <p>
        <NuxtLink :to="configureLink" class="link" data-field="cost">
          {{ t('widget.no_cost_limit_action') }}
        </NuxtLink>
      </p>
    </div>
  </div>
</template>
