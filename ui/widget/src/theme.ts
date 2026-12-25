import { safeUrl } from './links';

export type Layout = 'bubble' | 'panel' | 'container' | 'page';
export type Scheme = 'light' | 'dark';
export interface Palette { accent: string; surface: string; text: string; }
export interface Texts { title?: string; greeting?: string; lead?: string; suggestions?: string[]; }
export interface Look {
  layout: Layout;
  side: 'left' | 'right';
  edge: number;
  radius: number;
  font: 'site' | 'system';
  light: Palette;
  dark: Palette;
  logo?: string;
  launcherText: string;
  texts: Record<string, Texts>;
}

const systemFont = 'system-ui, -apple-system, "Segoe UI", Roboto, sans-serif';
const hex = /^#[0-9a-f]{6}$/i;

function oneOf<T extends string>(value: unknown, allowed: readonly T[], otherwise: T): T {
  return allowed.includes(value as T) ? value as T : otherwise;
}

function whole(value: unknown, max: number, otherwise: number): number {
  return typeof value === 'number' && Number.isInteger(value) && value >= 0 && value <= max ? value : otherwise;
}

function short(value: unknown, max: number): string | undefined {
  return typeof value === 'string' && value !== '' && value.length <= max ? value : undefined;
}

const record = (value: unknown): Record<string, unknown> => (typeof value === 'object' && value !== null ? value as Record<string, unknown> : {});

function textsOf(value: unknown): Texts {
  const raw = record(value);
  const out: Texts = {
    title: short(raw.title, 40),
    greeting: short(raw.greeting, 80),
    lead: short(raw.lead, 120),
    suggestions: Array.isArray(raw.suggestions) ? raw.suggestions.filter(item => short(item, 80)).slice(0, 4) as string[] : undefined,
  };
  return Object.fromEntries(Object.entries(out).filter(([, item]) => item !== undefined));
}

/** The look from the server's config and the host's overrides, each value checked and a later layer winning. */
export function resolveLook(...layers: unknown[]): Look {
  const look: Look = {
    layout: 'bubble',
    side: 'right',
    edge: 20,
    radius: 16,
    font: 'site',
    light: { accent: '#18181b', surface: '#ffffff', text: '#18181b' },
    dark: { accent: '#f4f4f5', surface: '#1c1c1f', text: '#f4f4f5' },
    logo: undefined,
    launcherText: '',
    texts: {},
  };
  for (const layer of layers.map(record)) {
    const theme = record(layer.theme);
    look.layout = oneOf(layer.layout, ['bubble', 'panel', 'container', 'page'], look.layout);
    look.side = oneOf(layer.side, ['left', 'right'], look.side);
    look.edge = whole(layer.edge_offset, 100, look.edge);
    look.radius = whole(theme.radius, 24, look.radius);
    look.font = oneOf(theme.font, ['site', 'system'], look.font);
    for (const scheme of ['light', 'dark'] as const) {
      for (const name of ['accent', 'surface', 'text'] as const) {
        const color = record(theme[scheme])[name];
        if (typeof color === 'string' && hex.test(color)) {
          look[scheme][name] = color;
        }
      }
    }
    const logo = safeUrl(layer.logo_url);
    if (logo?.startsWith('https:')) {
      look.logo = logo;
    }
    look.launcherText = short(layer.launcher_text, 24) ?? look.launcherText;
    for (const [locale, texts] of Object.entries(record(layer.texts))) {
      look.texts[locale] = { ...look.texts[locale], ...textsOf(texts) };
    }
  }
  return look;
}

function luminance(color: string): number {
  const [r, g, b] = [1, 3, 5].map((at) => {
    const v = Number.parseInt(color.slice(at, at + 2), 16) / 255;
    return v <= 0.04045 ? v / 12.92 : ((v + 0.055) / 1.055) ** 2.4;
  });
  return 0.2126 * r! + 0.7152 * g! + 0.0722 * b!;
}

function contrast(a: string, b: string): number {
  const [low, high] = [luminance(a), luminance(b)].sort((x, y) => x - y);
  return (high! + 0.05) / (low! + 0.05);
}

/** White or near black, whichever reads better on the color. */
export function onColor(color: string): string {
  return contrast(color, '#ffffff') >= contrast(color, '#18181b') ? '#ffffff' : '#18181b';
}

export function themeProperties(look: Look, scheme: Scheme, siteFont = 'inherit'): Record<string, string> {
  const palette = look[scheme];
  return {
    '--oa-accent': palette.accent,
    '--oa-on-accent': onColor(palette.accent),
    '--oa-surface': palette.surface,
    '--oa-text': palette.text,
    '--oa-radius': `${look.radius}px`,
    '--oa-edge': `${look.edge}px`,
    '--oa-font': look.font === 'system' ? systemFont : siteFont,
  };
}
