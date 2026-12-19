import type { Meta, StoryObj } from '@storybook/vue3-vite';
import ActivityList from './ActivityList.vue';

const labels = {
  caption: 'Activity',
  when: 'When',
  actor: 'Who',
  action: 'Action',
  target: 'Target',
  reason: 'Reason',
  empty: 'No activity yet',
  emptyBody: 'Changes to members, invites, API keys and organization settings show up here.',
  loadMore: 'Load more',
};

const rows = [
  { id: 'Ev1tR7wQ2xKp9VbNc3HzL', when: 'Dec 1, 2026, 5:00 PM', actor: 'ann@example.com', action: 'Changed a member\'s role', target: 'Ub4tR7wQ2xKp9VbNc3HzL', reason: '' },
  { id: 'Ev2tR7wQ2xKp9VbNc3HzL', when: 'Dec 1, 2026, 4:12 PM', actor: 'ann@example.com', action: 'Sent an invite', target: 'budi@example.com', reason: '' },
  { id: 'Ev3tR7wQ2xKp9VbNc3HzL', when: 'Nov 30, 2026, 9:41 AM', actor: 'API key …k9Zq', action: 'Revoked an API key', target: 'a1B2', reason: '' },
];

const meta = {
  title: 'Activity/ActivityList',
  component: ActivityList,
  args: { rows, labels, more: true },
} satisfies Meta<typeof ActivityList>;

export default meta;
type Story = StoryObj<typeof meta>;

const render: Story['render'] = args => ({
  components: { ActivityList },
  setup: () => ({ args }),
  template: '<div class="max-w-4xl p-8"><ActivityList v-bind="args" /></div>',
});

export const Default: Story = { render };

export const LastPage: Story = { args: { more: false }, render };

export const Empty: Story = { args: { rows: [], more: false }, render };

export const Loading: Story = { args: { rows: [], loading: true, more: false }, render };
