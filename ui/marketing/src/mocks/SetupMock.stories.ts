import type { Meta, StoryObj } from '@storybook/vue3-vite';
import { en } from '../content/en';
import { id } from '../content/id';
import SetupMock from './SetupMock.vue';

const meta: Meta<typeof SetupMock> = {
  title: 'Mocks/SetupMock',
  component: SetupMock,
  args: { copy: en.setup },
  render: args => ({
    components: { SetupMock },
    setup: () => ({ args }),
    template: `<div class="p-6"><SetupMock v-bind="args" /></div>`,
  }),
};
export default meta;
type Story = StoryObj<typeof SetupMock>;

export const Looping: Story = {};
export const LoopingId: Story = { args: { copy: id.setup } };
export const ReducedMotion: Story = { globals: { motion: 'reduce' } };
export const Final: Story = {
  globals: { motion: 'reduce' },
  render: () => ({
    components: { SetupMock },
    setup: () => ({ en: en.setup, id: id.setup }),
    template: `<div class="grid gap-6 p-6"><SetupMock :copy="en" /><SetupMock :copy="id" /></div>`,
  }),
};
