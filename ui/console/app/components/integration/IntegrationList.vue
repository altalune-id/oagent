<script setup lang="ts">
import type { Integration } from '~/stores/integrations';
import AppButton from '#base/components/ui/AppButton.vue';
import Section from '#base/components/ui/Section.vue';

export interface IntegrationListLabels {
  connect: string;
  reconnect: string;
  disconnect: string;
  actsAs: string;
  status: Record<Integration['status'], string>;
  connectedAs: (item: Integration) => string;
  reason: (item: Integration) => string;
  connectHint: (item: Integration) => string;
}

const { items, canWrite, projectId, returnTo, actionFor, labels } = defineProps<{
  items: Integration[],
  canWrite: boolean,
  projectId: string,
  returnTo: string,
  actionFor: (catalogId: string) => string,
  labels: IntegrationListLabels,
}>();

defineEmits<{ disconnect: [catalogId: string] }>();

const badges = { connected: 'badge-success', reconnect_needed: 'badge-warning', not_connected: 'badge-ghost' } as const;
</script>

<template>
  <div class="flex flex-col gap-4">
    <Section v-for="item in items" :key="item.catalogId" :title="item.name" :description="item.description">
      <template #actions>
        <span class="badge badge-sm" :class="badges[item.status]">{{ labels.status[item.status] }}</span>
      </template>
      <p v-if="item.status !== 'not_connected' && item.account" class="text-ui wrap-anywhere">
        {{ labels.connectedAs(item) }}
      </p>
      <p v-if="item.status === 'connected'" class="text-xs text-base-content/70">
        {{ labels.actsAs }}
      </p>
      <div v-if="item.status === 'reconnect_needed' && item.reason" role="status" class="alert alert-warning alert-soft text-base-content text-ui wrap-anywhere">
        {{ labels.reason(item) }}
      </div>
      <p v-if="item.status === 'not_connected' && canWrite" class="text-xs text-base-content/70">
        {{ labels.connectHint(item) }}
      </p>
      <div v-if="canWrite" class="flex flex-wrap items-center gap-2">
        <form method="post" :action="actionFor(item.catalogId)">
          <input type="hidden" name="project_id" :value="projectId">
          <input type="hidden" name="return_to" :value="returnTo">
          <AppButton type="submit" size="sm">
            {{ item.status === 'not_connected' ? labels.connect : labels.reconnect }}
          </AppButton>
        </form>
        <AppButton v-if="item.status !== 'not_connected'" variant="error" soft size="sm" @click="$emit('disconnect', item.catalogId)">
          {{ labels.disconnect }}
        </AppButton>
      </div>
    </Section>
  </div>
</template>
