<script setup lang="ts">
import type { NavGroup } from '#base/components/ui/types';
import SidebarNav from '#base/components/ui/SidebarNav.vue';
import SidebarUser from '~/components/layout/SidebarUser.vue';
import OrgSelector from '~/components/org/OrgSelector.vue';

const route = useRoute();
const { t } = useI18n();
const nav = computed<NavGroup>(() => ({
  label: t('admin.platform'),
  items: [
    { key: 'admin-orgs', label: t('admin.orgs_title'), to: '/admin/orgs', icon: 'lucide:building-2', active: route.path.startsWith('/admin/orgs') },
    { key: 'admin-users', label: t('admin.users_title'), to: '/admin/users', icon: 'lucide:users', active: route.path.startsWith('/admin/users') },
    { key: 'admin-limits', label: t('admin.limits_title'), to: '/admin/limits', icon: 'lucide:gauge', active: route.path.startsWith('/admin/limits') },
    { key: 'admin-activity', label: t('admin.activity_title'), to: '/admin/activity', icon: 'lucide:history', active: route.path.startsWith('/admin/activity') },
  ],
}));
</script>

<template>
  <SidebarNav :label="t('admin.platform')" :groups="[nav]">
    <template #top>
      <OrgSelector />
    </template>
    <template #footer>
      <SidebarUser />
    </template>
  </SidebarNav>
</template>
