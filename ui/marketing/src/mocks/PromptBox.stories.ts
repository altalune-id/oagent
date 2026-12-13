import type { Meta, StoryObj } from '@storybook/vue3-vite';
import PromptBox from './PromptBox.vue';
import { heroCopyEn } from './samples';

const meta: Meta<typeof PromptBox> = {
  title: 'Mocks/PromptBox',
  component: PromptBox,
  args: { text: heroCopyEn.prompt, sendLabel: heroCopyEn.send, typing: false, typed: true, pressing: false },
  render: args => ({
    components: { PromptBox },
    setup: () => ({ args }),
    template: `<div class="max-w-xl p-6"><PromptBox v-bind="args" /></div>`,
  }),
};
export default meta;
type Story = StoryObj<typeof PromptBox>;

export const Empty: Story = { args: { typed: false } };
export const Typing: Story = { args: { typing: true, typed: false } };
export const Pressing: Story = { args: { pressing: true } };
