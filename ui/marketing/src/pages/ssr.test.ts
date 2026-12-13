import { createHead as createClientHead } from '@unhead/vue/client';
import { createHead as createServerHead } from '@unhead/vue/server';
import { describe, expect, it, vi } from 'vite-plus/test';
import { createSSRApp, h } from 'vue';
import { renderToString } from 'vue/server-renderer';
import { copy } from '../content';
import HomePage from './HomePage.vue';

describe.each(['en', 'id'] as const)('HomePage %s', (locale) => {
  it('renders on the server with every final frame', async () => {
    const app = createSSRApp({ render: () => h(HomePage, { locale }) });
    app.use(createServerHead());
    const html = await renderToString(app);
    expect(html).toContain(copy[locale].hero.prefix);
    expect(html).toContain(copy[locale].mocks.hero.answer);
    expect(html).toContain(copy[locale].mocks.approval.approved);
    expect(html).toContain(copy[locale].mocks.spend.limitReached);
    expect(html).not.toContain('data-inview="false"');
  });

  it('hydrates without a mismatch', async () => {
    const server = createSSRApp({ render: () => h(HomePage, { locale }) });
    server.use(createServerHead());
    const el = document.createElement('div');
    el.innerHTML = await renderToString(server);
    document.body.append(el);
    const warn = vi.spyOn(console, 'warn').mockImplementation(() => {});
    const error = vi.spyOn(console, 'error').mockImplementation(() => {});
    const client = createSSRApp({ render: () => h(HomePage, { locale }) });
    client.use(createClientHead());
    client.mount(el);
    const messages = [...warn.mock.calls, ...error.mock.calls].flat().map(String).filter(m => m.includes('Hydration'));
    client.unmount();
    el.remove();
    warn.mockRestore();
    error.mockRestore();
    expect(messages).toEqual([]);
  });
});
