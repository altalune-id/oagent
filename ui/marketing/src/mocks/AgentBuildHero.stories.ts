import type { Meta, StoryObj } from '@storybook/vue3-vite';
import AgentBuildHero from './AgentBuildHero.vue';
import { heroCopyEn, heroCopyId } from './samples';

const meta: Meta<typeof AgentBuildHero> = {
  title: 'Mocks/AgentBuildHero',
  component: AgentBuildHero,
  args: { copy: heroCopyEn },
  render: args => ({
    components: { AgentBuildHero },
    setup: () => ({ args }),
    template: `<div class="p-6"><AgentBuildHero v-bind="args" /></div>`,
  }),
};
export default meta;
type Story = StoryObj<typeof AgentBuildHero>;

export const FrameEmpty: Story = { args: { frame: 'empty' } };
export const FrameTyped: Story = { args: { frame: 'typed' } };
export const FrameCard: Story = { args: { frame: 'card' } };
export const FrameFinal: Story = { args: { frame: 'final' } };
export const Picked: Story = { args: { picked: 'app' } };
export const Looping: Story = {};
export const LoopingId: Story = { args: { copy: heroCopyId } };
export const Mobile: Story = { args: { copy: heroCopyId }, globals: { viewport: { value: 'mobile' } } };
export const ReducedMotion: Story = { globals: { motion: 'reduce' } };
