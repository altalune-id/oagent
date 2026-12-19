<script setup lang="ts">
import { useAuthStore } from '~/stores/auth';

const { text = '', icon = 'lucide:eye' } = defineProps<{ text?: string, icon?: string }>();
const { t } = useI18n();
const auth = useAuthStore();
const shown = computed(() => (auth.me?.support ? t('support.changes_off') : text || t('project.read_only')));
</script>

<template>
  <div role="note" class="alert items-start text-ui">
    <Icon :name="icon" size="16" class="shrink-0 text-info" aria-hidden="true" />
    <span>{{ shown }}</span>
  </div>
</template>
