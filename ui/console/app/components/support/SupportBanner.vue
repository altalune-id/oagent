<script setup lang="ts">
import type { ShownError } from '#base/lib/apperror/message';
import AppButton from '#base/components/ui/AppButton.vue';
import ErrorText from '#base/components/ui/ErrorText.vue';

export interface SupportBannerLabels {
  acting: string;
  mode: string;
  reason: string;
  renew: string;
  exit: string;
}

const { orgName, reason, timeLeft, labels, busy = false, error = null } = defineProps<{
  orgName: string,
  reason: string,
  timeLeft: string,
  labels: SupportBannerLabels,
  busy?: boolean,
  error?: ShownError | null,
}>();

const emit = defineEmits<{ renew: [], exit: [] }>();
</script>

<template>
  <div role="status" class="alert alert-warning alert-horizontal sticky top-0 z-50 grid-cols-[auto_minmax(0,1fr)_auto] gap-2 rounded-none px-3 py-1.5 text-ui sm:px-4" data-testid="support-banner">
    <Icon name="lucide:eye" size="16" class="shrink-0" aria-hidden="true" />
    <div class="flex min-w-0 items-center gap-x-1.5">
      <span class="min-w-0 truncate"><span class="font-medium max-sm:sr-only">{{ labels.acting }}:</span> {{ orgName }}</span>
      <span class="whitespace-nowrap" aria-hidden="true" data-testid="support-dot">·</span>
      <span class="font-medium whitespace-nowrap">{{ labels.mode }}</span>
      <span class="whitespace-nowrap max-sm:hidden" aria-hidden="true" data-testid="support-dot">·</span>
      <span class="line-clamp-1 min-w-0 flex-1 break-all max-sm:sr-only" :title="reason" data-testid="support-reason">{{ labels.reason }}: {{ reason }}</span>
      <span class="whitespace-nowrap" aria-hidden="true" data-testid="support-dot">·</span>
      <span class="tabular-nums whitespace-nowrap" data-testid="support-time">{{ timeLeft }}</span>
      <ErrorText :error="error" />
    </div>
    <div class="flex shrink-0 gap-2">
      <AppButton variant="outline" size="xs" :disabled="busy" @click="emit('renew')">
        {{ labels.renew }}
      </AppButton>
      <AppButton variant="neutral" size="xs" :busy="busy" @click="emit('exit')">
        {{ labels.exit }}
      </AppButton>
    </div>
  </div>
</template>
