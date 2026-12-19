<script setup lang="ts">
import AppShell from '#base/components/ui/AppShell.vue';
import AdminNav from '~/components/admin/AdminNav.vue';
import { useStaffOnly } from '~/components/admin/useStaffOnly';
import ConsoleTopBar from '~/components/layout/ConsoleTopBar.vue';
import { useUIStore } from '~/stores/ui';

const route = useRoute();
const ui = useUIStore();
const allowed = await useStaffOnly();

watch(() => route.fullPath, () => {
  ui.navOpen = false;
});
</script>

<template>
  <AppShell v-if="allowed" v-model:open="ui.navOpen" full breakpoint="lg">
    <ConsoleTopBar />
    <main class="min-w-0 flex-1 p-4 lg:p-6">
      <NuxtPage />
    </main>
    <template #sidebar>
      <AdminNav />
    </template>
  </AppShell>
</template>
