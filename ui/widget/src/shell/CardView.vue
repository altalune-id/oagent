<script setup lang="ts">
import type { Card, CardValue } from '../card';
import type { MessageKey } from '../i18n';

import { computed, h } from 'vue';
import { formatValue } from '../card';
import { translate } from '../i18n';

const props = defineProps<{ card: Card, locale: string }>();

const t = (key: MessageKey, values?: Record<string, string | number>): string => translate(props.locale, key, values);
const data = computed(() => props.card.data);
const title = computed(() => data.value?.title || t('cardDetails'));
const named = computed(() => !!data.value?.rows.some(row => row.name));
const detail = computed(() => data.value?.component === 'DetailCard');
const empty = computed(() => !detail.value && !data.value?.rows.length);
const numeric = (value?: CardValue): boolean => value?.kind === 'number' || value?.kind === 'money';
const shown = (values: readonly CardValue[]): CardValue[] => values.filter(value => value.value);
function Shown({ value }: { value: CardValue }) {
  const text = formatValue(value, props.locale);
  return value.kind === 'badge' && text ? h('span', { class: 'tag' }, text) : text;
}
Shown.props = ['value'];
</script>

<template>
  <div class="card" role="group" :aria-label="title">
    <p v-if="!data" class="fallback">
      {{ card.fallback }}
    </p>
    <template v-else>
      <h3 v-if="data.title" :aria-hidden="data.component === 'TableCard' && !empty ? 'true' : undefined">
        {{ data.title }}
      </h3>
      <dl v-if="detail && data.fields.length">
        <template v-for="(field, at) in data.fields" :key="at">
          <dt>{{ field.label }}</dt>
          <dd><Shown :value="field" /></dd>
        </template>
      </dl>
      <p v-else-if="empty" class="note">
        {{ data.empty || t('cardEmpty') }}
      </p>
      <ul v-else-if="data.component === 'ListCard'">
        <li v-for="(row, at) in data.rows" :key="at">
          <strong v-if="row.name">{{ row.name }}</strong>
          <dl>
            <template v-for="(field, cell) in shown(row.fields)" :key="cell">
              <dt>{{ field.label }}</dt>
              <dd><Shown :value="field" /></dd>
            </template>
          </dl>
        </li>
      </ul>
      <div v-else-if="!detail" class="scroll" role="region" :aria-label="title" tabindex="0">
        <table>
          <caption class="sr">
            {{ title }}
          </caption>
          <thead>
            <tr>
              <th v-if="named" scope="col">
                <span class="sr">{{ t('cardItem') }}</span>
              </th>
              <th v-for="(column, at) in data.columns" :key="at" scope="col" :class="{ num: numeric(data.rows[0]?.fields[at]) }">
                <span class="cell">{{ column }}</span>
              </th>
            </tr>
          </thead>
          <tbody>
            <tr v-for="(row, at) in data.rows" :key="at">
              <th v-if="named" scope="row">
                <span class="cell">{{ row.name }}</span>
              </th>
              <td v-for="(field, cell) in row.fields" :key="cell" :class="{ num: numeric(field) }">
                <span class="cell"><Shown :value="field" /></span>
              </td>
            </tr>
          </tbody>
        </table>
      </div>
      <p v-if="data.more > 0" class="note">
        {{ t('cardMore', { n: data.more }) }}
      </p>
      <div v-if="data.links.length" class="links">
        <a v-for="(link, at) in data.links" :key="at" :href="link.url" target="_blank" rel="noopener noreferrer">
          <span>{{ link.label }}</span>
          <span class="host">{{ link.host }}</span>
        </a>
      </div>
    </template>
  </div>
</template>
