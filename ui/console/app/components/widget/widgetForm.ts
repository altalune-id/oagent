import type { MessageInitShape } from '@bufbuild/protobuf';
import type { Widget, WidgetConfigSchema, WidgetPalette } from '#gen/widget/v1/widget_pb';
import { create } from '@bufbuild/protobuf';
import { UpdateWidgetRequestSchema, WidgetFont, WidgetLayout, WidgetSide } from '#gen/widget/v1/widget_pb';

export const textLocales = ['en-US', 'id-ID'] as const;

export type TextLocale = (typeof textLocales)[number];

export type ColorKey = 'accent' | 'surface' | 'text';

export type Palette = Record<ColorKey, string>;

export interface TextsForm {
  title: string;
  greeting: string;
  lead: string;
  suggestions: string[];
}

export type StoredWidget = Pick<Widget, 'name' | 'enabled' | 'allowAnonymous' | 'allowSigned' | 'directLink' | 'allowedOrigins' | 'dailyRunCap' | 'config' | 'effectiveConfig'>;

export interface WidgetForm {
  name: string;
  enabled: boolean;
  allowAnonymous: boolean;
  allowSigned: boolean;
  directLink: boolean;
  sites: string;
  cap: string;
  layout: WidgetLayout;
  side: WidgetSide;
  launcherText: string;
  light: Palette;
  dark: Palette;
  radius: number;
  font: WidgetFont;
  texts: Record<TextLocale, TextsForm>;
  privacyUrl: string;
  contactUrl: string;
  signInUrl: string;
  logoUrl: string;
  // NOTE: what is stored and what is recommended, so a setting nobody changed is saved as it was.
  stored: Widget['config'];
  effective: Widget['effectiveConfig'];
}

const suggestionSlots = 4;

export function originsFrom(sites: string): string[] {
  return [...new Set(sites.split('\n').map(line => line.trim()).filter(Boolean))];
}

export function capFrom(cap: string): number | undefined {
  return /^\d+$/.test(cap) && Number(cap) > 0 ? Number(cap) : undefined;
}

function palette(p: WidgetPalette | undefined): Palette {
  return { accent: p?.accent ?? '', surface: p?.surface ?? '', text: p?.text ?? '' };
}

export function formFrom(widget: StoredWidget): WidgetForm {
  const stored = widget.config;
  const effective = widget.effectiveConfig;
  const texts = Object.fromEntries(textLocales.map((locale) => {
    const t = stored?.texts[locale];
    const suggestions = Array.from({ length: suggestionSlots }, (_, i) => t?.suggestions[i] ?? '');
    return [locale, { title: t?.title ?? '', greeting: t?.greeting ?? '', lead: t?.lead ?? '', suggestions }];
  })) as Record<TextLocale, TextsForm>;
  return {
    name: widget.name,
    enabled: widget.enabled,
    allowAnonymous: widget.allowAnonymous,
    allowSigned: widget.allowSigned,
    directLink: widget.directLink,
    sites: widget.allowedOrigins.join('\n'),
    cap: widget.dailyRunCap === undefined ? '' : String(widget.dailyRunCap),
    layout: effective?.layout ?? WidgetLayout.BUBBLE,
    side: effective?.side ?? WidgetSide.RIGHT,
    launcherText: stored?.launcherText ?? '',
    light: palette(effective?.theme?.light),
    dark: palette(effective?.theme?.dark),
    radius: effective?.theme?.radius ?? 0,
    font: effective?.theme?.font ?? WidgetFont.SITE,
    texts,
    privacyUrl: stored?.privacyUrl ?? '',
    contactUrl: stored?.contactUrl ?? '',
    signInUrl: stored?.signInUrl ?? '',
    logoUrl: stored?.logoUrl ?? '',
    stored,
    effective,
  };
}

function chosen<T>(shown: T, stored: T, unset: T, recommended: T | undefined): T {
  return stored === unset && shown === recommended ? unset : shown;
}

function paletteOut(shown: Palette, stored: WidgetPalette | undefined, recommended: WidgetPalette | undefined): Palette {
  return {
    accent: chosen(shown.accent, stored?.accent ?? '', '', recommended?.accent),
    surface: chosen(shown.surface, stored?.surface ?? '', '', recommended?.surface),
    text: chosen(shown.text, stored?.text ?? '', '', recommended?.text),
  };
}

export function toConfig(form: WidgetForm): MessageInitShape<typeof WidgetConfigSchema> {
  const stored = form.stored;
  const effective = form.effective;
  const theme = stored?.theme;
  const light = paletteOut(form.light, theme?.light, effective?.theme?.light);
  const dark = paletteOut(form.dark, theme?.dark, effective?.theme?.dark);
  const radius = theme?.radius === undefined && form.radius === effective?.theme?.radius ? undefined : form.radius;
  const font = chosen(form.font, theme?.font ?? WidgetFont.UNSPECIFIED, WidgetFont.UNSPECIFIED, effective?.theme?.font);
  const set = (p: Palette) => (Object.values(p).some(Boolean) ? p : undefined);
  const hasTheme = !!set(light) || !!set(dark) || radius !== undefined || font !== WidgetFont.UNSPECIFIED;
  const texts = Object.fromEntries(textLocales.flatMap((locale) => {
    const t = form.texts[locale];
    const out = { title: t.title, greeting: t.greeting, lead: t.lead, suggestions: t.suggestions.map(s => s.trim()).filter(Boolean) };
    return out.title || out.greeting || out.lead || out.suggestions.length > 0 ? [[locale, out]] : [];
  }));
  return {
    layout: chosen(form.layout, stored?.layout ?? WidgetLayout.UNSPECIFIED, WidgetLayout.UNSPECIFIED, effective?.layout),
    side: chosen(form.side, stored?.side ?? WidgetSide.UNSPECIFIED, WidgetSide.UNSPECIFIED, effective?.side),
    launcherText: form.launcherText,
    edgeOffset: stored?.edgeOffset,
    theme: hasTheme ? { light: set(light), dark: set(dark), radius, font } : undefined,
    texts,
    privacyUrl: form.privacyUrl.trim(),
    contactUrl: form.contactUrl.trim(),
    signInUrl: form.signInUrl.trim(),
    logoUrl: form.logoUrl.trim(),
  };
}

// toSettings is the whole of an update: the server resets every field left out.
export function toSettings(form: WidgetForm) {
  return create(UpdateWidgetRequestSchema, {
    name: form.name,
    enabled: form.enabled,
    allowAnonymous: form.allowAnonymous,
    allowSigned: form.allowSigned,
    directLink: form.directLink,
    allowedOrigins: originsFrom(form.sites),
    dailyRunCap: capFrom(form.cap),
    config: toConfig(form),
  });
}

export function worstCaseCents(cap: string, costLimitCents: number): number | null {
  const runs = capFrom(cap);
  return runs && costLimitCents > 0 ? runs * costLimitCents : null;
}

const hex = /^#[\da-f]{6}$/i;

function luminance(color: string): number {
  const [r, g, b] = [1, 3, 5].map((i) => {
    const c = Number.parseInt(color.slice(i, i + 2), 16) / 255;
    return c <= 0.040_45 ? c / 12.92 : ((c + 0.055) / 1.055) ** 2.4;
  }) as [number, number, number];
  return 0.2126 * r + 0.7152 * g + 0.0722 * b;
}

function ratio(a: string, b: string): number {
  const [hi, lo] = [luminance(a), luminance(b)].sort((x, y) => y - x) as [number, number];
  return (hi + 0.05) / (lo + 0.05);
}

// contrastProblems names the colors too faint on their background: text under 7:1, the accent under 3:1.
export function contrastProblems(p: Palette): ColorKey[] {
  if (!hex.test(p.surface)) {
    return [];
  }
  const faint = (color: string, min: number) => hex.test(color) && ratio(color, p.surface) < min;
  return [...(faint(p.text, 7) ? ['text' as const] : []), ...(faint(p.accent, 3) ? ['accent' as const] : [])];
}
