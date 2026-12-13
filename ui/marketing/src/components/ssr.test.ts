import type { Component } from 'vue';
import { describe, expect, it } from 'vite-plus/test';
// @vitest-environment node
import { createSSRApp, h } from 'vue';
import { renderToString } from 'vue/server-renderer';
import CopyPromptBar from './CopyPromptBar.vue';
import FaqList from './FaqList.vue';
import FeatureBlock from './FeatureBlock.vue';
import PhraseRotator from './PhraseRotator.vue';
import PlugInStory from './PlugInStory.vue';

async function render(
  component: Component,
  props: Record<string, unknown> = {},
  slots: Record<string, () => unknown> = {},
) {
  return renderToString(createSSRApp({ render: () => h(component, props, slots) }));
}

describe('page components render on the server', () => {
  it('PhraseRotator renders on the server, no data-inview', async () => {
    const html = await render(PhraseRotator, { phrases: ['a', 'b'] });
    expect(html).toContain('<span class="sr-only">a</span>');
    expect(html).not.toContain('data-inview');
  });

  it('PlugInStory renders on the server', async () => {
    const steps = [1, 2, 3].map(n => ({ title: `t${n}`, body: `b${n}`, typed: `x${n}` }));
    const html = await render(PlugInStory, { steps });
    expect(html).toContain('x3');
    expect(html).not.toContain('data-inview');
  });

  it('CopyPromptBar renders on the server', async () => {
    const html = await render(CopyPromptBar, {
      prompt: 'p://x',
      copyLabel: 'C',
      manualHint: 'M',
      copiedLabel: 'D',
      hint: 'H',
      successHint: 'S',
    });
    expect(html).toContain('p://x');
    expect(html).not.toContain('data-inview');
  });

  it('FeatureBlock and FaqList render on the server', async () => {
    const block = await render(FeatureBlock, { title: 'T', body: 'B' });
    const faq = await render(FaqList, { title: 'F', items: [{ q: 'Q', a: 'A' }] });
    for (const html of [block, faq]) {
      expect(html).not.toContain('data-inview');
    }
    expect(faq).toContain('<details');
  });
});
