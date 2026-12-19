// @vitest-environment happy-dom
import { create } from '@bufbuild/protobuf';
import { flushPromises } from '@vue/test-utils';
import { createPinia, setActivePinia } from 'pinia';
import { beforeEach, describe, expect, it, vi } from 'vitest';
import { AdminOrgSchema, LimitOverrideSchema, LimitRowSchema } from '#gen/admin/v1/admin_pb';
import { mountPage } from '#test/mount-page';
import { setClient, setRoute } from '#test/nuxt-globals';
import Limits from '~/pages/admin/limits.vue';

const orgId = 'B6rTn2YkM8wQz3XpN5vGd';

function admin() {
  const c = {
    listOrgs: vi.fn().mockResolvedValue({ orgs: [create(AdminOrgSchema, { id: orgId, slug: 'acme', name: 'Acme', plan: 'first' })] }),
    listUsers: vi.fn().mockResolvedValue({ users: [] }),
    listLimits: vi.fn().mockResolvedValue({
      limits: [
        create(LimitRowSchema, { key: 'org.projects', subjectKind: 'org', defaultValue: 4n, planValue: 10n, effective: 10n }),
        create(LimitRowSchema, { key: 'org.members', subjectKind: 'org', defaultValue: 5n, effective: 5n }),
      ],
      overrides: [create(LimitOverrideSchema, { subjectKind: 'org', subjectId: orgId, subjectName: 'Acme', key: 'org.members', value: -1n })],
      plans: ['first', 'pro'],
    }),
    setLimit: vi.fn().mockResolvedValue({}),
    clearLimit: vi.fn().mockResolvedValue({}),
  };
  setClient('$adminClient', c);
  return c;
}

const row = (w: Awaited<ReturnType<typeof mountPage>>, text: string) => w.findAll('tbody tr').find(r => r.text().includes(text))!;

beforeEach(() => {
  setActivePinia(createPinia());
  setRoute({ path: '/admin/limits' });
});

describe('admin limits', () => {
  it('shows default, plan value and effective per key for the plan, and the overrides', async () => {
    const c = admin();
    const w = await mountPage(Limits);
    expect(c.listLimits).toHaveBeenCalledWith({ plan: 'first' });
    const projects = row(w, 'org.projects').text();
    expect(projects).toContain('4');
    expect(projects).toContain('10');
    expect(row(w, 'Acme').text()).toContain('limits.unlimited');
  });

  it('lists every catalogue plan, draws each table in one frame, and starts the override target unchosen', async () => {
    admin();
    const w = await mountPage(Limits, { attachTo: document.body });
    expect(w.findAll('header select option, [data-testid=plan] option').map(o => o.text())).toEqual(['first', 'pro']);
    expect(w.findAll('.rounded-box .rounded-box table')).toHaveLength(0);
    await w.findAll('button').find(b => b.text().includes('limits.add_override'))!.trigger('click');
    const first = w.get('dialog select:nth-of-type(1)');
    const target = w.findAll('dialog select')[1]!;
    expect(first.exists()).toBe(true);
    const placeholder = target.find('option');
    expect(placeholder.text()).toBe('limits.choose_org');
    expect(placeholder.attributes('disabled')).toBeDefined();
    expect((target.element as HTMLSelectElement).value).toBe('');
    w.unmount();
  });

  it('edits a plan value from its row', async () => {
    const c = admin();
    const w = await mountPage(Limits, { attachTo: document.body });
    await row(w, 'org.projects').findAll('button').find(b => b.text() === 'common.edit')!.trigger('click');
    await w.get('dialog input[type="number"]').setValue('12');
    await w.findAll('dialog button').find(b => b.text() === 'common.save')!.trigger('click');
    await flushPromises();
    expect(c.setLimit).toHaveBeenCalledWith({ target: { target: { case: 'plan', value: 'first' } }, key: 'org.projects', value: 12n });
    w.unmount();
  });

  it('clears an override after a confirm', async () => {
    const c = admin();
    const w = await mountPage(Limits, { attachTo: document.body });
    await row(w, 'Acme').findAll('button').find(b => b.text() === 'limits.clear')!.trigger('click');
    await w.findAll('dialog button').find(b => b.text() === 'limits.clear')!.trigger('click');
    await flushPromises();
    expect(c.clearLimit).toHaveBeenCalledWith({ target: { target: { case: 'orgId', value: orgId } }, key: 'org.members' });
    w.unmount();
  });
});
