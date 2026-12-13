import type { Meta, StoryObj } from '@storybook/vue3-vite';
import { en } from '../content/en';
import { id } from '../content/id';
import ConsoleMock from './ConsoleMock.vue';

const meta: Meta<typeof ConsoleMock> = {
  title: 'Mocks/ConsoleMock',
  component: ConsoleMock,
  args: { copy: en.mocks.console },
  render: args => ({
    components: { ConsoleMock },
    setup: () => ({ args }),
    template: `<div class="max-w-md p-6"><ConsoleMock v-bind="args" /></div>`,
  }),
};
export default meta;
type Story = StoryObj<typeof ConsoleMock>;

export const Conversations: Story = { args: { variant: 'conversations' } };
export const Memory: Story = { args: { variant: 'memory' } };
export const Tools: Story = { args: { variant: 'tools' } };
export const Model: Story = { args: { variant: 'model' } };
export const ToolsId: Story = { args: { variant: 'tools', copy: id.mocks.console } };
