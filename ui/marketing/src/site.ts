export type Locale = 'en' | 'id';

export interface SitePage {
  locale: Locale;
  path: '/' | '/id/';
  hreflang: 'en' | 'id';
  ogLocale: 'en_US' | 'id_ID';
}

export interface FamilyApp {
  name: string;
  href: string;
}

const origin = 'https://altalune.id';

export const site = {
  origin,
  base: '/oagent/',
  pages: [
    { locale: 'en', path: '/', hreflang: 'en', ogLocale: 'en_US' },
    { locale: 'id', path: '/id/', hreflang: 'id', ogLocale: 'id_ID' },
  ] as readonly SitePage[],
  xDefault: 'en' as Locale,
  apps: [
    { name: 'Yasaku', href: `${origin}/yasaku/` },
    { name: 'GOpenWA', href: `${origin}/gopenwa/` },
    { name: 'OAgent', href: `${origin}/oagent/` },
    { name: 'Othra', href: `${origin}/othra/` },
    { name: 'OpenSheet', href: `${origin}/opensheet/` },
  ] as readonly FamilyApp[],
  loginUrl: 'https://oagent.altalune.id/login',
  mcpUrl: 'https://oagent.altalune.id/mcp',
  githubUrl: 'https://github.com/altalune-id/oagent',
  githubRepo: 'altalune-id/oagent',
  termsUrl: 'https://oagent.altalune.id/terms',
  privacyUrl: 'https://oagent.altalune.id/privacy',
} as const;

export function pageUrl(page: SitePage): string {
  return site.origin + site.base + page.path.slice(1);
}

export function isNoindex(value: string | undefined): boolean {
  return value !== 'false';
}

export const appHost = new URL(site.loginUrl).host;
