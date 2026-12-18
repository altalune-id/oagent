// @vitest-environment happy-dom
import { create } from '@bufbuild/protobuf';
import { flushPromises, mount } from '@vue/test-utils';
import { createPinia, setActivePinia } from 'pinia';
import { beforeEach, describe, expect, it, vi } from 'vitest';
import { nextTick } from 'vue';
import { WhoamiResponseSchema } from '#gen/auth/v1/auth_pb';
import { mountPage } from '#test/mount-page';
import { setClient, setRoute } from '#test/nuxt-globals';
import ProjectReadOnlyNote from '~/components/project/ProjectReadOnlyNote.vue';
import OrgShell from '~/pages/o/[org].vue';
import { useAuthStore } from '~/stores/auth';
import { useOrgsStore } from '~/stores/orgs';

const orgId = 'B6rTn2YkM8wQz3XpN5vGd';

beforeEach(() => {
  setActivePinia(createPinia());
  vi.stubGlobal('definePageMeta', vi.fn());
});

describe('a support visit in the org shell', () => {
  it('keeps the shell standing when the visited org leaves the list on exit', async () => {
    useOrgsStore().items = [{ id: orgId, slug: 'acme', name: 'Acme' }];
    useOrgsStore().loaded = true;
    setClient('$authClient', { whoami: vi.fn().mockResolvedValue(create(WhoamiResponseSchema, { permissions: ['project:read'] })) });
    setClient('$projectClient', { listProjects: vi.fn().mockResolvedValue({ projects: [] }) });
    setRoute({ path: '/o/acme/projects/web', params: { org: 'acme', project: 'web' } });
    const errorHandler = vi.fn();
    await mountPage(OrgShell, { global: { config: { errorHandler }, stubs: { NuxtPage: true, ProjectSidebar: true, AppSidebar: true, AgentSidebar: true, ConsoleTopBar: true } } });
    useOrgsStore().items = [];
    await nextTick();
    await flushPromises();
    expect(errorHandler).not.toHaveBeenCalled();
  });

  it('says the visit ended, not "not found", when Back returns to an org the visit has left', async () => {
    useOrgsStore().items = [];
    useOrgsStore().loaded = true;
    useState('support-ended', () => '').value = 'acme';
    setClient('$authClient', { whoami: vi.fn().mockResolvedValue(create(WhoamiResponseSchema, {})) });
    setRoute({ path: '/o/acme', params: { org: 'acme' } });
    const errorHandler = vi.fn();
    await mountPage(OrgShell, { global: { config: { errorHandler }, stubs: { NuxtPage: true, AppSidebar: true, ConsoleTopBar: true } } });
    expect(errorHandler.mock.calls[0]?.[0]).toMatchObject({ statusCode: 404, statusMessage: 'support.ended' });
  });

  it('says changes are off during a read-only visit instead of naming the owners', async () => {
    useAuthStore().me = { source: 'oidc', staff: true, support: { orgSlug: 'acme' } } as never;
    const w = mount(ProjectReadOnlyNote, { props: { text: 'settings.read_only' } });
    expect(w.text()).toBe('support.changes_off');
    useAuthStore().me = { source: 'oidc' } as never;
    await nextTick();
    expect(w.text()).toBe('settings.read_only');
  });
});
