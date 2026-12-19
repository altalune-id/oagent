import { createPinia, setActivePinia } from 'pinia';
import { beforeEach, describe, expect, it, vi } from 'vitest';
import { ref } from 'vue';
import { connectError, setClient, setKnownKeys } from '#test/nuxt-globals';
import { useAdminStore } from '~/stores/admin';
import { useLimitEdit } from './useLimitEdit';

const orgId = 'B6rTn2YkM8wQz3XpN5vGd';

function client(over: Record<string, ReturnType<typeof vi.fn>> = {}) {
  const c = {
    setLimit: vi.fn().mockResolvedValue({}),
    clearLimit: vi.fn().mockResolvedValue({}),
    listLimits: vi.fn().mockResolvedValue({ limits: [], overrides: [] }),
    ...over,
  };
  setClient('$adminClient', c);
  return c;
}

describe('useLimitEdit', () => {
  beforeEach(() => {
    setActivePinia(createPinia());
  });

  it('sets a plan value from its row and reloads that plan', async () => {
    const c = client();
    const edit = useLimitEdit(ref('first'));
    edit.show({ kind: 'plan', subject: 'first', key: 'org.projects', value: 4 });
    expect(edit.open.value).toBe(true);
    edit.value.value = 10;
    await edit.submit();
    expect(c.setLimit).toHaveBeenCalledWith({ target: { target: { case: 'plan', value: 'first' } }, key: 'org.projects', value: 10n });
    expect(c.listLimits).toHaveBeenCalledWith({ plan: 'first' });
    expect(edit.open.value).toBe(false);
  });

  it('sends -1 when Unlimited is on', async () => {
    const c = client();
    const edit = useLimitEdit(ref('first'));
    edit.show({ kind: 'plan', subject: 'first', key: 'org.members', value: -1 });
    expect(edit.unlimited.value).toBe(true);
    edit.value.value = 7;
    await edit.submit();
    expect(c.setLimit.mock.calls[0]![0].value).toBe(-1n);
  });

  it('targets an org, a user or a project override by public id', async () => {
    const c = client();
    const edit = useLimitEdit(ref('first'));
    for (const [kind, kase] of [['org', 'orgId'], ['user', 'userId'], ['project', 'projectId']] as const) {
      edit.show();
      edit.kind.value = kind;
      edit.subject.value = ` ${orgId} `;
      edit.key.value = 'org.members';
      edit.value.value = 3;
      await edit.submit();
      expect(c.setLimit).toHaveBeenLastCalledWith({ target: { target: { case: kase, value: orgId } }, key: 'org.members', value: 3n });
    }
  });

  it('checks the subject and key before sending', async () => {
    const c = client();
    const edit = useLimitEdit(ref('first'));
    edit.show();
    edit.kind.value = 'org';
    edit.subject.value = 'not-an-id';
    await edit.submit();
    expect(c.setLimit).not.toHaveBeenCalled();
    expect(edit.subjectError.value).toBeTruthy();
    expect(edit.errors.value.key).toBeTruthy();
  });

  it('places LIM002 under the key field', async () => {
    setKnownKeys('apperror.LIM002_subject', 'limits.key_org_members');
    client({ setLimit: vi.fn().mockRejectedValue(connectError('LIM002', { reason: 'subject', key: 'org.members' })) });
    const edit = useLimitEdit(ref('first'));
    edit.show({ kind: 'user', subject: orgId, key: 'org.members', value: 3 });
    await edit.submit();
    expect(edit.errors.value.key).toBe('apperror.LIM002_subject|{"reason":"subject","key":"limits.key_org_members"}');
    expect(edit.error.value).toBeNull();
    expect(edit.open.value).toBe(true);
    edit.hide();
    expect(edit.open.value).toBe(false);
  });

  it('asks for 0 or more unless Unlimited is on', async () => {
    const c = client();
    const edit = useLimitEdit(ref('first'));
    edit.show({ kind: 'plan', subject: 'first', key: 'org.projects', value: 4 });
    edit.value.value = -3;
    await edit.submit();
    expect(c.setLimit).not.toHaveBeenCalled();
    expect(edit.errors.value.value).toBe('limits.value_min');
    edit.unlimited.value = true;
    await edit.submit();
    expect(c.setLimit).toHaveBeenCalledTimes(1);
  });

  it('offers only the limits that apply to the chosen target', async () => {
    client();
    const admin = useAdminStore();
    admin.limits = [
      { key: 'user.orgs_joined', subjectKind: 'user', defaultValue: 5, effective: 5 },
      { key: 'org.members', subjectKind: 'org', defaultValue: 5, effective: 5 },
      { key: 'project.agents', subjectKind: 'project', defaultValue: 5, effective: 5 },
    ];
    const edit = useLimitEdit(ref('first'));
    edit.show();
    expect(edit.kind.value).toBe('org');
    expect(edit.subject.value).toBe('');
    expect(edit.keyOptions.value.map(k => k.key)).toEqual(['org.members']);
    expect(edit.key.value).toBe('');
    edit.key.value = 'org.members';
    edit.setKind('user');
    expect(edit.keyOptions.value.map(k => k.key)).toEqual(['user.orgs_joined']);
    expect(edit.key.value, 'changing Applies to starts the limit over').toBe('');
    edit.setKind('plan');
    expect(edit.keyOptions.value).toHaveLength(3);
  });

  it('sends nothing until a target and a limit are chosen', async () => {
    const c = client();
    const edit = useLimitEdit(ref('first'));
    edit.show();
    expect(edit.ready.value).toBe(false);
    await edit.submit();
    expect(c.setLimit).not.toHaveBeenCalled();
    expect(edit.subjectError.value).toBe('limits.choose_org_error');
    edit.subject.value = 'B6rTn2YkM8wQz3XpN5vGd';
    expect(edit.ready.value).toBe(false);
    edit.key.value = 'org.members';
    expect(edit.ready.value).toBe(true);
  });

  it('clears an override, which reverts it to the plan value', async () => {
    const c = client();
    const edit = useLimitEdit(ref('first'));
    await edit.clear({ subjectKind: 'user', subjectId: orgId, subjectName: 'ann@example.com', key: 'user.orgs_joined', value: 9 });
    expect(c.clearLimit).toHaveBeenCalledWith({ target: { target: { case: 'userId', value: orgId } }, key: 'user.orgs_joined' });
    expect(c.listLimits).toHaveBeenCalledWith({ plan: 'first' });
  });
});
