<script setup lang="ts">
import type { ShownError } from '#base/lib/apperror/message';
import type { OpenwaDeviceItem, OpenwaOrgItem, OpenwaProjectItem } from '~/stores/channels';
import { computed, ref, watch } from 'vue';
import AppButton from '#base/components/ui/AppButton.vue';
import ErrorText from '#base/components/ui/ErrorText.vue';
import FormField from '#base/components/ui/FormField.vue';
import LoadingStatus from '#base/components/ui/LoadingStatus.vue';

export interface OpenwaPickerLabels {
  hint: string;
  org: string;
  project: string;
  device: string;
  notManager: string;
  empty: string;
  bind: string;
  loading: string;
  chooseOrg: string;
  chooseProject: string;
  chooseDevice: string;
}

const { orgs, projects, devices, loading = false, binding = false, error = null, labels, org: initialOrg = '', project: initialProject = '', device: initialDevice = '' } = defineProps<{
  orgs: OpenwaOrgItem[],
  projects: OpenwaProjectItem[],
  devices: OpenwaDeviceItem[],
  loading?: boolean,
  binding?: boolean,
  error?: ShownError | null,
  labels: OpenwaPickerLabels,
  org?: string,
  project?: string,
  device?: string,
}>();

const emit = defineEmits<{
  org: [id: string],
  project: [id: string],
  bind: [choice: { org: string, project: string, device: string }],
}>();

const org = ref(initialOrg);
const project = ref(initialProject);
const device = ref(initialDevice);
watch(() => initialOrg, v => (org.value = v));
watch(() => initialProject, v => (project.value = v));
watch(() => initialDevice, v => (device.value = v));

const notManager = computed(() => orgs.find(o => o.id === org.value)?.manager === false);
const noDevices = computed(() => !!project.value && !loading && devices.length === 0);

function chooseOrg(id: string) {
  org.value = id;
  project.value = '';
  device.value = '';
  emit('org', id);
}

function chooseProject(id: string) {
  project.value = id;
  device.value = '';
  emit('project', id);
}
</script>

<template>
  <div class="flex flex-col gap-3">
    <p class="text-ui wrap-anywhere">
      {{ labels.hint }}
    </p>
    <FormField :label="labels.org">
      <template #default="{ id, describedBy, invalid }">
        <select :id="id" class="select select-sm text-ui w-full" :value="org" :disabled="loading || !orgs.length" :aria-describedby="describedBy" :aria-invalid="invalid" @change="chooseOrg(($event.target as HTMLSelectElement).value)">
          <option value="" disabled>
            {{ labels.chooseOrg }}
          </option>
          <option v-for="o in orgs" :key="o.id" :value="o.id">
            {{ o.name }} ({{ o.slug }})
          </option>
        </select>
      </template>
    </FormField>
    <div v-if="notManager" role="alert" class="alert alert-warning alert-soft text-base-content text-ui wrap-anywhere">
      <Icon name="lucide:triangle-alert" size="16" class="shrink-0" aria-hidden="true" />
      <span>{{ labels.notManager }}</span>
    </div>
    <FormField :label="labels.project">
      <template #default="{ id, describedBy, invalid }">
        <select :id="id" class="select select-sm text-ui w-full" :value="project" :disabled="!org || notManager" :aria-describedby="describedBy" :aria-invalid="invalid" @change="chooseProject(($event.target as HTMLSelectElement).value)">
          <option value="" disabled>
            {{ labels.chooseProject }}
          </option>
          <option v-for="p in projects" :key="p.id" :value="p.id">
            {{ p.name }} ({{ p.slug }})
          </option>
        </select>
      </template>
    </FormField>
    <FormField :label="labels.device">
      <template #default="{ id, describedBy, invalid }">
        <select :id="id" v-model="device" class="select select-sm text-ui w-full" :disabled="!project || noDevices" :aria-describedby="describedBy" :aria-invalid="invalid">
          <option value="" disabled>
            {{ labels.chooseDevice }}
          </option>
          <option v-for="d in devices" :key="d.id" :value="d.id">
            {{ [d.name, d.phone].filter(Boolean).join(' · ') }}
          </option>
        </select>
      </template>
    </FormField>
    <LoadingStatus v-if="loading" :label="labels.loading" />
    <p v-if="noDevices" class="text-ui text-base-content/70">
      {{ labels.empty }}
    </p>
    <ErrorText :error="error" />
    <div>
      <AppButton size="sm" :busy="binding" :disabled="!org || !project || !device" @click="emit('bind', { org, project, device })">
        {{ labels.bind }}
      </AppButton>
    </div>
  </div>
</template>
