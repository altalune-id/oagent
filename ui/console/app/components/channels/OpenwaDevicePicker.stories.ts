import type { Meta, StoryObj } from '@storybook/vue3-vite';
import OpenwaDevicePicker from './OpenwaDevicePicker.vue';

const orgs = [
  { id: 'org_1', slug: 'altalune', name: 'Altalune', manager: true },
  { id: 'org_2', slug: 'tetangga', name: 'Tetangga', manager: false },
];
const projects = [
  { id: 'prj_1', slug: 'rumah', name: 'Rumah' },
  { id: 'prj_2', slug: 'kantor', name: 'Kantor' },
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
      org: 'Organization',
      project: 'Project',
      device: 'Device',
      notManager: 'You are not an owner or admin here, so oagent cannot add its webhook.',
      empty: 'No devices in this project',
      bind: 'Connect device',
      loading: 'Loading',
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

export const Picking: Story = { args: { org: 'altalune', project: 'rumah', device: 'dev_8fK2pQ7mXr9Lt4Wv' }, render };

export const Reconnect: Story = { args: { org: 'altalune', project: 'rumah', device: 'dev_Zq3Lm8Wn2Xv7Kp4R' }, render };

export const NotManager: Story = { args: { org: 'tetangga' }, render };

export const NoDevices: Story = { args: { org: 'altalune', project: 'rumah', devices: [] }, render };

export const ManagerRoleError: Story = {
  args: { org: 'altalune', project: 'rumah', device: 'dev_8fK2pQ7mXr9Lt4Wv', error: { message: 'Only an owner or admin of the GOpenWA org can connect a number. Ask one to connect it.', reference: '' } },
  render,
};
