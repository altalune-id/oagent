import type { Meta, StoryObj } from '@storybook/vue3-vite';
import type { Integration } from '~/stores/integrations';
import IntegrationList from './IntegrationList.vue';

const yasaku: Integration = {
  catalogId: 'yasaku',
  name: 'Yasaku',
  description: 'Record expenses and read budgets in Yasaku.',
  toolPrefix: 'yasaku',
  status: 'not_connected',
  reason: '',
  mcpServerId: '',
  account: '',
  issuerHost: '',
  connectedById: '',
  connectedByName: '',
  connectedAt: null,
};
const connected: Integration = { ...yasaku, status: 'connected', mcpServerId: 'UxVy4UK3vmrHzPZ273hCA', account: 'budi@example.com', issuerHost: 'othra.altalune.id', connectedById: 'V3StGXR8Z5jdHj6BmyT2a', connectedByName: 'Budi', connectedAt: new Date('2026-05-01T10:00:00Z') };

const meta = {
  title: 'Integrations/IntegrationList',
  component: IntegrationList,
  args: {
    items: [yasaku],
    canWrite: true,
    projectId: 'x6MH9WPWjktMwCBKHy4pF',
    returnTo: '/console/o/acme/projects/web/settings/integrations',
    actionFor: (id: string) => `/integrations/${id}/connect`,
    labels: {
      connect: 'Connect',
      reconnect: 'Reconnect',
      disconnect: 'Disconnect',
      actsAs: 'Every agent in this project calls it as this account, for anyone who can message the agent.',
      status: { connected: 'Connected', not_connected: 'Not connected', reconnect_needed: 'Reconnect needed' },
      connectedAs: (i: Integration) => `Connected as ${i.account} on ${i.issuerHost}, by ${i.connectedByName}`,
      connectHint: (i: Integration) => `You'll be sent to sign in and approve access. Agents in this project will then use ${i.name} as you.`,
      reason: () => 'The connection expired or was revoked. Reconnect it in Integrations.',
    },
  },
} satisfies Meta<typeof IntegrationList>;

export default meta;
type Story = StoryObj<typeof meta>;

const render: Story['render'] = args => ({
  components: { IntegrationList },
  setup: () => ({ args }),
  template: '<div class="max-w-3xl p-8"><IntegrationList v-bind="args" /></div>',
});

export const Empty: Story = { args: { items: [] }, render };

export const NotConnected: Story = { render };

export const Connected: Story = { args: { items: [connected] }, render };

export const ReconnectNeeded: Story = { args: { items: [{ ...connected, status: 'reconnect_needed', reason: 'invalid_grant' }] }, render };

export const ReadOnly: Story = { args: { items: [connected], canWrite: false }, render };
