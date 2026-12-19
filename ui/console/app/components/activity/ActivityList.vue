<script setup lang="ts">
import type { Column } from '#base/components/ui/types';
import type { ShownError } from '#base/lib/apperror/message';
import { computed } from 'vue';
import AppButton from '#base/components/ui/AppButton.vue';
import DataTable from '#base/components/ui/DataTable.vue';
import EmptyState from '#base/components/ui/EmptyState.vue';
import ErrorText from '#base/components/ui/ErrorText.vue';

export interface ActivityRow {
  id: string;
  when: string;
  actor: string;
  action: string;
  target: string;
  reason: string;
}

export interface ActivityListLabels {
  caption: string;
  when: string;
  actor: string;
  action: string;
  target: string;
  reason: string;
  empty: string;
  emptyBody: string;
  loadMore: string;
}

const { rows, labels, loading = false, more = false, moreError = null } = defineProps<{
  rows: ActivityRow[],
  labels: ActivityListLabels,
  loading?: boolean,
  more?: boolean,
  moreError?: ShownError | null,
}>();

const emit = defineEmits<{ loadMore: [] }>();

const columns = computed<Column[]>(() => [
  { key: 'when', label: labels.when, muted: true },
  { key: 'actor', label: labels.actor },
  { key: 'action', label: labels.action },
  { key: 'target', label: labels.target, mono: true },
  ...(rows.some(r => r.reason) ? [{ key: 'reason', label: labels.reason, muted: true }] : []),
]);
</script>

<template>
  <div class="flex flex-col gap-3">
    <DataTable :columns="columns" :rows="rows" row-key="id" :caption="labels.caption" :loading="loading && rows.length === 0" stacked>
      <template #cell-when="{ row }">
        <span class="whitespace-nowrap">{{ row.when }}</span>
      </template>
      <template #cell-target="{ row }">
        <span class="break-all">{{ row.target }}</span>
      </template>
      <template #empty>
        <EmptyState icon="lucide:history" :title="labels.empty" :body="labels.emptyBody" />
      </template>
    </DataTable>
    <div v-if="more" class="flex flex-wrap items-center gap-3">
      <AppButton variant="outline" size="sm" :busy="loading" @click="emit('loadMore')">
        {{ labels.loadMore }}
      </AppButton>
      <div v-if="moreError" data-testid="activity-more-error">
        <ErrorText :error="moreError" />
      </div>
    </div>
  </div>
</template>
