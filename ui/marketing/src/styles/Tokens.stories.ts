import type { Meta, StoryObj } from '@storybook/vue3-vite';

const colors = ['base-100', 'base-200', 'base-300', 'base-content', 'primary', 'secondary', 'accent', 'neutral', 'info', 'success', 'warning', 'error'];
const scale = [
  { token: 'display-1', className: 'font-display text-display-1 font-bold' },
  { token: 'display-2', className: 'font-display text-display-2 font-bold' },
  { token: 'h3', className: 'text-h3 font-semibold' },
  { token: 'lead', className: 'text-lead' },
  { token: 'body', className: 'text-body' },
  { token: 'eyebrow', className: 'font-mono text-eyebrow font-medium uppercase' },
  { token: 'mono', className: 'font-mono' },
];

const meta: Meta = { title: 'Tokens' };
export default meta;

export const Tokens: StoryObj = {
  render: () => ({
    setup: () => ({ colors, scale }),
    template: `
      <div class="space-y-10 p-6">
        <div class="grid grid-cols-2 gap-4 md:grid-cols-4">
          <div v-for="c in colors" :key="c" class="brutal p-3">
            <div class="h-12 rounded-field" :style="{ background: 'var(--color-' + c + ')' }"></div>
            <p class="mt-2 font-mono text-sm">{{ c }}</p>
          </div>
        </div>
        <div class="space-y-4">
          <p v-for="s in scale" :key="s.token" :class="s.className">{{ s.token }}: The quick brown fox</p>
        </div>
        <span class="badge badge-lg bg-base-100 brutal font-mono">How it works</span>
        <div class="flex flex-wrap gap-4">
          <a class="btn btn-primary btn-lg btn-shove" href="#">Primary</a>
          <a class="btn btn-lg bg-base-100 btn-shove" href="#">Secondary</a>
          <a class="btn btn-accent btn-sm btn-brutal" href="#">Nav CTA</a>
        </div>
        <div class="card bg-base-100 shadow-card p-6">shadow-card</div>
        <div class="card bg-base-100 shadow-pop p-6">shadow-pop</div>
        <div class="dot-grid border-y-2 border-[var(--brutal-line)] bg-[var(--hero-bg)] p-10 text-[var(--hero-fg)]">hero band</div>
      </div>`,
  }),
};
