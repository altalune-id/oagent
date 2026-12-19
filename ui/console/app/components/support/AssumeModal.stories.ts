import type { Meta, StoryObj } from '@storybook/vue3-vite';
import AssumeModal from './AssumeModal.vue';

const labels = {
  title: 'Acme · audited on both sides',
  body: 'You are about to view a customer organization. A reason is required, and the organization\'s owners can see this visit. Access expires in 60 minutes.',
  reason: 'Reason',
  required: 'required',
  cancel: 'Cancel',
  submit: 'Enter organization',
};

const meta = {
  title: 'Support/AssumeModal',
  component: AssumeModal,
  args: { open: true, reason: '', labels },
} satisfies Meta<typeof AssumeModal>;

export default meta;
type Story = StoryObj<typeof meta>;

export const Empty: Story = {};

export const Filled: Story = { args: { reason: 'Ticket 4821: agent replies stopped after the model change' } };

export const FieldError: Story = { args: { reasonError: 'This field is required' } };

export const Refused: Story = { args: { reason: 'Ticket 4821', error: { message: 'You belong to this organization; open it directly instead of starting a support session' } } };

export const Busy: Story = { args: { reason: 'Ticket 4821', busy: true } };

export const Renew: Story = {
  args: {
    labels: { ...labels, title: 'Renew support session', body: 'Give a new reason. Access runs for 60 minutes from now.', submit: 'Renew' },
  },
};
