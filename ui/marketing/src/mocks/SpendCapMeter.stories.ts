import type { Meta, StoryObj } from '@storybook/vue3-vite';
import { spendCopyEn, spendCopyId } from './samples';
import SpendCapMeter from './SpendCapMeter.vue';

const meta: Meta<typeof SpendCapMeter> = {
  title: 'Mocks/SpendCapMeter',
  component: SpendCapMeter,
  args: { copy: spendCopyEn },
  render: args => ({
    components: { SpendCapMeter },
    setup: () => ({ args }),
    template: `<div class="max-w-md p-6"><SpendCapMeter v-bind="args" /></div>`,
  }),
};
export default meta;
type Story = StoryObj<typeof SpendCapMeter>;

export const Half: Story = { args: { toPercent: 50, frame: 'capped' } };
export const AtCap: Story = { args: { frame: 'capped' } };
export const Looping: Story = {};
export const LoopingId: Story = { args: { copy: spendCopyId } };
