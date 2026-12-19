import type { Meta, StoryObj } from '@storybook/vue3-vite';
import RoleEditModal from './RoleEditModal.vue';

const meta = {
  title: 'Roles/RoleEditModal',
  component: RoleEditModal,
  args: { open: true, name: '', description: '', permissions: [] },
} satisfies Meta<typeof RoleEditModal>;

export default meta;
type Story = StoryObj<typeof meta>;

export const Create: Story = {};

export const Edit: Story = {
  args: { editing: true, name: 'Agent editor', description: 'Builds agents, no providers.', permissions: ['org:read', 'project:read', 'agent:read', 'agent:write'] },
};

export const WithError: Story = {
  args: { name: 'Viewer', permissions: ['agent:read'], error: { message: 'A role named Viewer already exists', reference: 'Ref: req-1' }, fieldErrors: { name: 'A role named Viewer already exists' } },
};
