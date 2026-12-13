import type { Meta, StoryObj } from '@storybook/vue3-vite';
import ApprovalMock from './ApprovalMock.vue';
import { approvalCopyEn, approvalCopyId } from './samples';

const meta: Meta<typeof ApprovalMock> = {
  title: 'Mocks/ApprovalMock',
  component: ApprovalMock,
  args: { copy: approvalCopyEn },
  render: args => ({
    components: { ApprovalMock },
    setup: () => ({ args }),
    template: `<div class="max-w-md p-6"><ApprovalMock v-bind="args" /></div>`,
  }),
};
export default meta;
type Story = StoryObj<typeof ApprovalMock>;

export const Pending: Story = { args: { frame: 'pending' } };
export const Approved: Story = { args: { frame: 'approved' } };
export const Looping: Story = {};
export const LoopingId: Story = { args: { copy: approvalCopyId } };
