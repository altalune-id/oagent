import type { Meta, StoryObj } from '@storybook/vue3-vite';
import FeatureBlock from './FeatureBlock.vue';

const meta: Meta<typeof FeatureBlock> = {
  title: 'Components/FeatureBlock',
  component: FeatureBlock,
  args: {
    eyebrow: 'Feature',
    title: 'A clear headline for one feature',
    body: 'One or two sentences on what the feature does and why it matters.',
    bullets: ['First point', 'Second point', 'Third point'],
    image: { src: 'altalune-logo.png', alt: 'Example screenshot', width: 512, height: 512 },
  },
  render: args => ({
    components: { FeatureBlock },
    setup: () => ({ args }),
    template: `<div class="mx-auto max-w-6xl px-4 py-16 md:px-6"><FeatureBlock v-bind="args" /></div>`,
  }),
};
export default meta;
type Story = StoryObj<typeof FeatureBlock>;

export const Default: Story = {};
export const Reverse: Story = { args: { reverse: true } };
export const WithVisualSlot: Story = {
  render: args => ({
    components: { FeatureBlock },
    setup: () => ({ args }),
    template: `
      <div class="mx-auto max-w-6xl px-4 py-16 md:px-6">
        <FeatureBlock v-bind="args">
          <template #visual><div class="grid h-64 place-items-center bg-base-300 font-mono">custom visual</div></template>
        </FeatureBlock>
      </div>`,
  }),
};
