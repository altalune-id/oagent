import type { Meta, StoryObj } from '@storybook/vue3-vite';
import { heroCopyEn, heroCopyId } from '../mocks/samples';
import ChannelTabs from './ChannelTabs.vue';

const tabsOf = (copy: typeof heroCopyEn) => (['whatsapp', 'app', 'try'] as const).map(id => ({ id, label: copy.tabs[id] }));

const meta: Meta<typeof ChannelTabs> = {
  title: 'Components/ChannelTabs',
  component: ChannelTabs,
  args: { tabs: tabsOf(heroCopyEn), active: 'whatsapp', ready: true, label: heroCopyEn.tabsLabel, idBase: 'story-tab', panelId: 'story-panel' },
  render: args => ({
    components: { ChannelTabs },
    setup: () => ({ args }),
    template: `<div class="w-[276px] p-4"><ChannelTabs v-bind="args" @pick="args.active = $event" /></div>`,
  }),
};
export default meta;
type Story = StoryObj<typeof ChannelTabs>;

export const Default: Story = {};
export const DefaultId: Story = { args: { tabs: tabsOf(heroCopyId), label: heroCopyId.tabsLabel } };
