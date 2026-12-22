import type { Meta, StoryObj } from '@storybook/vue3-vite';
import OpenwaDevicePicker from './OpenwaDevicePicker.vue';

const orgIds = ['3f1c2a64-9b0e-4d57-8a21-6c5e7d90b1aa', '5a8b1c3d-2e4f-4a6b-9c7d-8e9f0a1b2c3d'] as const;
const projectIds = ['7d2e9b10-44aa-4c3f-9e68-1b2c3d4e5f60', '9e4f2a61-55bb-4d40-8f79-2c3d4e5f6071'] as const;
const orgs = [
  { id: orgIds[0], slug: 'altalune', name: 'Altalune', manager: true },
  { id: orgIds[1], slug: 'tetangga', name: 'Tetangga', manager: false },
];
const projects = [
  { id: projectIds[0], slug: 'rumah', name: 'Rumah' },
  { id: projectIds[1], slug: 'kantor', name: 'Kantor' },
];
const devices = [
  { id: 'dev_8fK2pQ7mXr9Lt4Wv', name: 'Phone Budi', phone: '+628111', state: 'ready' },
  { id: 'dev_Zq3Lm8Wn2Xv7Kp4R', name: 'Phone Sari', phone: '+628222', state: 'ready' },
];

const meta = {
  title: 'Channels/OpenwaDevicePicker',
  component: OpenwaDevicePicker,
  args: {
    orgs,
    projects,
    devices,
    labels: {
      hint: 'You\'re signed in to GOpenWA. Pick the number oagent should answer. Its messages will arrive in this agent.',
      org: 'GOpenWA organization',
      project: 'GOpenWA project',
      device: 'Device',
      notManager: 'Only an owner or admin of this GOpenWA organization can connect a number. Ask one to connect it, or pick another organization.',
      empty: 'No devices in this project. Add one in GOpenWA, then come back.',
      bind: 'Connect device',
      loading: 'Loading',
      chooseOrg: 'Choose an organization',
      chooseProject: 'Choose a project',
      chooseDevice: 'Choose a device',
    },
  },
} satisfies Meta<typeof OpenwaDevicePicker>;

export default meta;
type Story = StoryObj<typeof meta>;

const render: Story['render'] = args => ({
  components: { OpenwaDevicePicker },
  setup: () => ({ args }),
  template: '<div class="max-w-md p-8"><OpenwaDevicePicker v-bind="args" /></div>',
});

export const Loading: Story = { args: { orgs: [], projects: [], devices: [], loading: true }, render };

export const Picking: Story = { args: { org: orgIds[0], project: projectIds[0], device: 'dev_8fK2pQ7mXr9Lt4Wv' }, render };

export const Reconnect: Story = { args: { org: orgIds[0], project: projectIds[0], device: 'dev_Zq3Lm8Wn2Xv7Kp4R' }, render };

export const NotManager: Story = { args: { org: orgIds[1] }, render };

export const NoDevices: Story = { args: { org: orgIds[0], project: projectIds[0], devices: [] }, render };

export const ManagerRoleError: Story = {
  args: { org: orgIds[0], project: projectIds[0], device: 'dev_8fK2pQ7mXr9Lt4Wv', error: { message: 'Only an owner or admin of the GOpenWA organization can connect a number. Ask one to connect it.', reference: '' } },
  render,
};
