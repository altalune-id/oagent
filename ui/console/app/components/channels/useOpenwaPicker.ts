import type { ShownError } from '#base/lib/apperror/message';
import type { OpenwaDeviceItem, OpenwaOrgItem, OpenwaProjectItem } from '~/stores/channels';
import { ref } from 'vue';
import { useErrorMessage } from '#base/composables/useErrorMessage';
import { useChannelsStore } from '~/stores/channels';

// useOpenwaPicker walks a signed-in connection's GOpenWA orgs, projects and devices, one list per choice, and binds the chosen device; on a reconnect it starts from the pins already stored.
export function useOpenwaPicker(connectionId: () => string) {
  const channels = useChannelsStore();
  const errorMessage = useErrorMessage();

  const orgs = ref<OpenwaOrgItem[]>([]);
  const projects = ref<OpenwaProjectItem[]>([]);
  const devices = ref<OpenwaDeviceItem[]>([]);
  const org = ref('');
  const project = ref('');
  const device = ref('');
  const loading = ref(false);
  const binding = ref(false);
  const error = ref<ShownError | null>(null);

  async function guarded(fallback: string, run: () => Promise<void>) {
    loading.value = true;
    error.value = null;
    try {
      await run();
    } catch (e) {
      error.value = errorMessage(e, fallback);
    } finally {
      loading.value = false;
    }
  }

  async function pickOrg(id: string) {
    org.value = id;
    project.value = '';
    device.value = '';
    projects.value = [];
    devices.value = [];
    if (id) {
      await guarded('error.load_channels', async () => {
        projects.value = await channels.listProjects(connectionId(), id);
      });
    }
  }

  async function pickProject(id: string) {
    project.value = id;
    device.value = '';
    devices.value = [];
    if (id) {
      await guarded('error.load_channels', async () => {
        devices.value = await channels.listDevices(connectionId(), id);
      });
    }
  }

  async function load() {
    const pinned = Object.values(channels.byAgent).flat().find(c => c.id === connectionId());
    await guarded('error.load_channels', async () => {
      orgs.value = await channels.listOrgs(connectionId());
      if (!pinned || !orgs.value.some(o => o.id === pinned.openwaOrg)) {
        return;
      }
      org.value = pinned.openwaOrg;
      projects.value = await channels.listProjects(connectionId(), org.value);
      if (!projects.value.some(p => p.id === pinned.openwaProject)) {
        return;
      }
      project.value = pinned.openwaProject;
      devices.value = await channels.listDevices(connectionId(), project.value);
      if (devices.value.some(d => d.id === pinned.deviceId)) {
        device.value = pinned.deviceId;
      }
    });
  }

  async function bind() {
    if (binding.value || !org.value || !project.value || !device.value) {
      return false;
    }
    binding.value = true;
    error.value = null;
    try {
      await channels.bind(connectionId(), { org: org.value, project: project.value, device: device.value });
      return true;
    } catch (e) {
      error.value = errorMessage(e, 'error.save_channel');
      return false;
    } finally {
      binding.value = false;
    }
  }

  return { orgs, projects, devices, org, project, device, loading, binding, error, load, pickOrg, pickProject, bind };
}
