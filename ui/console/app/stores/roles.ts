import type { ShownError } from '#base/lib/apperror/message';
import type { Role as RolePB } from '#gen/role/v1/role_pb';
import { useErrorMessage } from '#base/composables/useErrorMessage';

export interface Role {
  id: string;
  name: string;
  description: string;
  permissions: string[];
  memberCount: number;
}

export interface RoleInput {
  name: string;
  description: string;
  permissions: string[];
}

export function toRole(r: RolePB): Role {
  return { id: r.id, name: r.name, description: r.description, permissions: [...r.permissions], memberCount: Number(r.memberCount) };
}

function byName(a: Role, b: Role): number {
  return a.name.localeCompare(b.name, undefined, { sensitivity: 'base' });
}

export const useRolesStore = defineStore('roles', () => {
  const items = ref<Role[]>([]);
  const loading = ref(false);
  const error = ref<ShownError | null>(null);

  const { $roleClient: client } = useNuxtApp();
  const errorMessage = useErrorMessage();
  let latest = 0;

  function byId(id: string) {
    return items.value.find(r => r.id === id);
  }

  async function load(orgId: string) {
    const mine = ++latest;
    loading.value = true;
    error.value = null;
    try {
      const res = await client.listRoles({ orgId });
      if (mine === latest) {
        items.value = (res.roles ?? []).map(toRole);
      }
    } catch (e) {
      if (mine === latest) {
        error.value = errorMessage(e, 'error.load_roles');
      }
    } finally {
      if (mine === latest) {
        loading.value = false;
      }
    }
  }

  async function create(orgId: string, input: RoleInput) {
    const res = await client.createRole({ orgId, ...input });
    if (res.role) {
      items.value = [...items.value, toRole(res.role)].sort(byName);
    }
  }

  async function update(id: string, input: RoleInput) {
    const res = await client.updateRole({ id, ...input });
    if (res.role) {
      const count = byId(id)?.memberCount ?? 0;
      items.value = items.value.map(r => (r.id === id ? { ...toRole(res.role!), memberCount: count } : r)).sort(byName);
    }
  }

  async function remove(id: string) {
    await client.deleteRole({ id });
    items.value = items.value.filter(r => r.id !== id);
  }

  return { items, loading, error, byId, load, create, update, remove };
});
