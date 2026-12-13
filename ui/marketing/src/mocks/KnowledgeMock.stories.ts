import type { Meta, StoryObj } from '@storybook/vue3-vite';
import KnowledgeMock from './KnowledgeMock.vue';
import { knowledgeCopyEn, knowledgeCopyId } from './samples';

const meta: Meta<typeof KnowledgeMock> = {
  title: 'Mocks/KnowledgeMock',
  component: KnowledgeMock,
  args: { copy: knowledgeCopyEn },
  render: args => ({
    components: { KnowledgeMock },
    setup: () => ({ args }),
    template: `<div class="max-w-md p-6"><KnowledgeMock v-bind="args" /></div>`,
  }),
};
export default meta;
type Story = StoryObj<typeof KnowledgeMock>;

export const Reading: Story = {
  render: args => ({
    components: { KnowledgeMock },
    setup: () => ({ args }),
    template: `<div class="max-w-md p-6" data-inview="false"><KnowledgeMock v-bind="args" /></div>`,
  }),
};
export const Ready: Story = {};
export const ReadyId: Story = { args: { copy: knowledgeCopyId } };
