<script setup lang="ts">
import CopyButton from '#base/components/ui/CopyButton.vue';

const { code, label } = defineProps<{ code: string, label: string }>();
const { t } = useI18n();
</script>

<template>
  <div class="flex min-w-0 flex-col gap-1">
    <div class="flex items-center justify-between gap-2">
      <p class="text-xs text-base-content/70">
        {{ label }}
      </p>
      <CopyButton :value="code" :label="t('common.copy_label', { label })" />
    </div>
    <pre class="rounded-box border border-base-300 bg-base-200 p-3 font-mono text-xs break-all whitespace-pre-wrap" tabindex="0" role="region" :aria-label="label"><code>{{ code }}</code></pre>
  </div>
</template>
