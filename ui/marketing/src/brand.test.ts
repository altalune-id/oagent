import { readFileSync } from 'node:fs';
import { resolve } from 'node:path';
import { describe, expect, it } from 'vite-plus/test';

describe('brand mark', () => {
  it('is the same file the console and sign-in pages use', () => {
    const site = readFileSync(resolve(import.meta.dirname, '../public/oagent-mark.svg'), 'utf8');
    const app = readFileSync(resolve(import.meta.dirname, '../../../internal/web/static/oagent-mark.svg'), 'utf8');
    expect(site).toBe(app);
  });
});
