import type { Meta, StoryObj } from '@storybook/vue3-vite';
import SupportBanner from './SupportBanner.vue';

const meta = {
  title: 'Support/SupportBanner',
  component: SupportBanner,
  args: {
    orgName: 'Acme',
    reason: 'Ticket 4821: agent replies stopped after the model change',
    timeLeft: '43 min left',
    labels: { acting: 'Acting in organization', mode: 'Read-only', reason: 'Reason', renew: 'Renew', exit: 'Exit' },
  },
} satisfies Meta<typeof SupportBanner>;

export default meta;
type Story = StoryObj<typeof meta>;

export const Default: Story = {};

export const Exiting: Story = { args: { busy: true } };

export const ExitFailed: Story = { args: { error: { message: 'Could not end the support session.' } } };
