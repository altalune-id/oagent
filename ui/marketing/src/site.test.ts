import { describe, expect, it } from 'vite-plus/test';
import { isNoindex, pageUrl, site } from './site';

describe('site', () => {
  it('builds absolute page urls under the base', () => {
    expect(site.pages.map(pageUrl)).toEqual([
      'https://altalune.id/oagent/',
      'https://altalune.id/oagent/id/',
    ]);
  });

  it('points at the oagent app, repo and its legal pages', () => {
    expect(site.loginUrl).toBe('https://oagent.altalune.id/login');
    expect(site.mcpUrl).toBe('https://oagent.altalune.id/mcp');
    expect(site.githubUrl).toBe('https://github.com/altalune-id/oagent');
    expect(site.termsUrl).toBe('https://oagent.altalune.id/terms');
    expect(site.privacyUrl).toBe('https://oagent.altalune.id/privacy');
  });

  it('keeps noindex on unless the value is exactly false', () => {
    expect(isNoindex(undefined)).toBe(true);
    expect(isNoindex('1')).toBe(true);
    expect(isNoindex('')).toBe(true);
    expect(isNoindex('false')).toBe(false);
  });

  it('links every family app absolutely from the origin', () => {
    expect(site.apps.length).toBe(5);
    for (const app of site.apps) {
      expect(app.href.startsWith(`${site.origin}/`)).toBe(true);
      expect(app.href.endsWith('/')).toBe(true);
    }
  });
});
