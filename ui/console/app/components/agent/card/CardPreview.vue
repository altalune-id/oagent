<script setup lang="ts">
import type { PreviewCard, PreviewValue } from './card';

const { card } = defineProps<{ card: PreviewCard }>();
const { t } = useI18n();

// NOTE: the website chat adds a first column only when some row has a name.
const named = computed(() => card.rows.some(row => row.name));
const shown = (v: PreviewValue) => (v.value && v.currency ? `${v.currency} ${v.value}` : v.value);
</script>

<template>
  <div class="flex flex-col gap-2 rounded-box border border-base-300 bg-base-100 p-3 text-ui break-words" data-testid="card-preview">
    <p v-if="card.title" class="font-semibold">
      {{ card.title }}
    </p>
    <dl v-if="card.fields.length" class="grid grid-cols-[minmax(0,auto)_minmax(0,1fr)] gap-x-3 gap-y-1">
      <template v-for="(v, i) in card.fields" :key="i">
        <dt class="text-base-content/70">
          {{ v.label }}
        </dt>
        <dd class="min-w-0 text-end">
          <span :class="{ 'badge badge-sm badge-soft text-base-content': v.kind === 'badge' }">{{ shown(v) }}</span>
        </dd>
      </template>
    </dl>
    <div v-if="card.layout === 'table' && card.rows.length" class="overflow-x-auto">
      <table class="table table-xs wrap-anywhere">
        <thead class="text-xs text-base-content/70">
          <tr>
            <th v-if="named" />
            <th v-for="(column, i) in card.columns" :key="i">
              {{ column }}
            </th>
          </tr>
        </thead>
        <tbody>
          <tr v-for="(row, r) in card.rows" :key="r">
            <th v-if="named" scope="row">
              {{ row.name }}
            </th>
            <td v-for="(v, i) in row.fields" :key="i">
              {{ shown(v) }}
            </td>
          </tr>
        </tbody>
      </table>
    </div>
    <ul v-else-if="card.rows.length" class="divide-y divide-base-300">
      <li v-for="(row, r) in card.rows" :key="r" class="py-1">
        <p v-if="row.name" class="font-medium">
          {{ row.name }}
        </p>
        <p v-for="(v, i) in row.fields.filter(f => f.value)" :key="i" class="flex justify-between gap-3">
          <span class="text-base-content/70">{{ v.label }}</span>
          <span class="min-w-0 text-end">{{ shown(v) }}</span>
        </p>
      </li>
    </ul>
    <p v-if="card.more" class="text-xs text-base-content/70">
      {{ t('card.more', { n: card.more }) }}
    </p>
    <p v-if="card.empty" class="text-base-content/70">
      {{ card.empty }}
    </p>
    <!-- NOTE: a preview never leaves the console, so the link is drawn and not followed. -->
    <div v-for="(link, i) in card.links" :key="i" class="flex flex-col gap-0.5">
      <span class="btn btn-sm w-fit text-ui" :title="link.url">{{ link.label }}</span>
      <span class="text-xs text-base-content/70">{{ link.host }}</span>
    </div>
  </div>
</template>
