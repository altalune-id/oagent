// @vitest-environment happy-dom
import { mount } from '@vue/test-utils';
import { createPinia, setActivePinia } from 'pinia';
import { beforeEach, describe, expect, it } from 'vitest';
import { defineComponent, h } from 'vue';
import { setRoute } from '#test/nuxt-globals';
import { useNavCrumbs } from '~/components/layout/useNavCrumbs';
import { useAdminStore } from '~/stores/admin';

function crumbsAt(path: string, params: Record<string, string> = {}) {
  setRoute({ path, params });
  let out: unknown;
  mount(defineComponent({
    setup() {
      out = useNavCrumbs().crumbs.value;
      return () => h('div');
    },
  }));
  return out;
}

beforeEach(() => {
  setActivePinia(createPinia());
});

describe('admin crumbs in the top bar', () => {
  it('name Platform and the page, like the sibling pages', () => {
    expect(crumbsAt('/admin/users')).toEqual([{ label: 'admin.platform', to: '/admin/orgs' }, { label: 'admin.users_title' }]);
    expect(crumbsAt('/admin/limits')).toEqual([{ label: 'admin.platform', to: '/admin/orgs' }, { label: 'admin.limits_title' }]);
  });

  it('lead from an organization back to the list', () => {
    useAdminStore().orgs = [{ id: 'B6rTn2YkM8wQz3XpN5vGd', slug: 'acme', name: 'Acme Corp', plan: 'first', isSystem: false, memberCount: 1, projectCount: 1 }];
    expect(crumbsAt('/admin/orgs/acme', { org: 'acme' })).toEqual([
      { label: 'admin.platform', to: '/admin/orgs' },
      { label: 'admin.orgs_title', to: '/admin/orgs' },
      { label: 'Acme Corp' },
    ]);
  });
});
