import type { Meta, StoryObj } from '@storybook/vue3-vite';
import ChannelPanel from './ChannelPanel.vue';
import { heroCopyEn } from './samples';

const meta: Meta<typeof ChannelPanel> = {
  title: 'Mocks/ChannelPanel',
  component: ChannelPanel,
  args: {
    tabs: [
      { id: 'whatsapp', label: heroCopyEn.tabs.whatsapp },
      { id: 'app', label: heroCopyEn.tabs.app },
      { id: 'try', label: heroCopyEn.tabs.try },
    ],
    active: 'whatsapp',
    badges: { app: heroCopyEn.appBadge, test: heroCopyEn.testBadge },
    messages: { ask: heroCopyEn.ask, answer: heroCopyEn.answer },
    shown: { ask: true, answer: true },
    clearing: false,
    tabsLabel: heroCopyEn.tabsLabel,
  },
  render: args => ({
    components: { ChannelPanel },
    setup: () => ({ args }),
    template: `<div class="w-[276px] p-4"><ChannelPanel v-bind="args" /></div>`,
  }),
};
export default meta;
type Story = StoryObj<typeof ChannelPanel>;

export const WhatsApp: Story = {};
export const YourApp: Story = { args: { active: 'app' } };
export const TryIt: Story = { args: { active: 'try' } };
export const Empty: Story = { args: { shown: { ask: false, answer: false }, ready: false } };
