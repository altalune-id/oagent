import type { ShownError } from '#base/lib/apperror/message';
import type { Role } from '../member/roles';
import type { Role as CustomRole } from '~/stores/roles';
import { create } from '@bufbuild/protobuf';
import scopes from '@shared/scope/scopes.json';
import { useConfirm } from '#base/composables/useConfirm';
import { useValidation } from '#base/composables/useValidation';
import { CreateRoleRequestSchema } from '#gen/role/v1/role_pb';
import { useRolesStore } from '~/stores/roles';
import { grants } from '../apikey/personal/grants';
import { builtinPermissions } from '../member/roles';

export interface ScopeGroup {
  resource: string;
  scopes: { name: string, labelKey: string }[];
}

// groupScopes lists the catalog by resource, in catalog order, for the permission grid.
export function groupScopes(): ScopeGroup[] {
  const out: ScopeGroup[] = [];
  for (const s of scopes) {
    const resource = s.name.split(':')[0] ?? s.name;
    let group = out.find(g => g.resource === resource);
    if (!group) {
      group = { resource, scopes: [] };
      out.push(group);
    }
    group.scopes.push({ name: s.name, labelKey: s.labelKey });
  }
  return out;
}

// expand turns a built-in role's wildcards into the exact catalog names a custom role stores.
export function expand(perms: string[]): string[] {
  return scopes.filter(s => grants(perms, s.name)).map(s => s.name);
}

// orgId is the org's public id.
export function useRoleEdit(orgId: string) {
  const roles = useRolesStore();
  const { t } = useI18n();
  const validation = useValidation(CreateRoleRequestSchema, {
    fields: ['name', 'description', 'permissions'],
    codes: { ROL002: 'name', ROL004: 'permissions' },
  });

  const modalOpen = ref(false);
  const editing = ref('');
  const name = ref('');
  const description = ref('');
  const permissions = ref<string[]>([]);
  const busy = ref(false);
  const error = ref<ShownError | null>(null);
  const emptyGrid = ref(false);
  const fieldErrors = computed(() => (emptyGrid.value ? { ...validation.errors.value, permissions: t('roles.permissions_required') } : validation.errors.value));
  const remover = useConfirm((r: CustomRole) => roles.remove(r.id), 'error.delete_role');

  function open(id = '') {
    const r = id ? roles.byId(id) : undefined;
    editing.value = r?.id ?? '';
    name.value = r?.name ?? '';
    description.value = r?.description ?? '';
    permissions.value = [...(r?.permissions ?? [])];
    error.value = null;
    emptyGrid.value = false;
    validation.clear();
    modalOpen.value = true;
  }

  function close() {
    modalOpen.value = false;
    error.value = null;
    validation.clear();
  }

  function copyFrom(role: Role) {
    permissions.value = expand(builtinPermissions[role]);
  }

  async function run(action: () => Promise<void>, shown: (e: unknown) => ShownError | null) {
    if (busy.value) {
      return;
    }
    busy.value = true;
    error.value = null;
    try {
      await action();
    } catch (e) {
      error.value = shown(e);
    } finally {
      busy.value = false;
    }
  }

  async function submit() {
    const input = { name: name.value.trim(), description: description.value.trim(), permissions: [...permissions.value] };
    emptyGrid.value = input.permissions.length === 0;
    if (emptyGrid.value) {
      return;
    }
    if (!validation.check(create(CreateRoleRequestSchema, { orgId, ...input }))) {
      error.value = validation.formError.value;
      return;
    }
    const fallback = editing.value ? 'error.update_role' : 'error.create_role';
    await run(async () => {
      if (editing.value) {
        await roles.update(editing.value, input);
      } else {
        await roles.create(orgId, input);
      }
      modalOpen.value = false;
    }, e => validation.fromServer(e, fallback));
  }

  function askDelete(id: string) {
    const r = roles.byId(id);
    if (r) {
      remover.ask(r);
    }
  }

  return {
    modalOpen,
    editing,
    name,
    description,
    permissions,
    busy,
    error,
    fieldErrors,
    remover,
    open,
    close,
    copyFrom,
    submit,
    askDelete,
  };
}
