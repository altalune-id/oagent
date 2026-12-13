import type { Meta, StoryObj } from '@storybook/vue3-vite';
import AgentCard from './AgentCard.vue';
import { heroCopyEn } from './samples';

const meta: Meta<typeof AgentCard> = {
  title: 'Mocks/AgentCard',
  component: AgentCard,
  args: {
    name: heroCopyEn.agent.name,
    rows: heroCopyEn.agent,
    approvedLabel: heroCopyEn.approved,
    approved: false,
    publishLabel: heroCopyEn.publish,
    version: heroCopyEn.version,
    liveLabel: heroCopyEn.live,
    pressing: false,
    animate: false,
  },
  render: args => ({
    components: { AgentCard },
    setup: () => ({ args }),
    template: `<div class="w-[332px] p-4"><AgentCard v-bind="args" /></div>`,
  }),
};
export default meta;
type Story = StoryObj<typeof AgentCard>;

export const Hidden: Story = { args: { shown: false, rowsShown: false, published: false } };
export const Published: Story = { args: { shown: true, rowsShown: true, published: true, approved: true } };
