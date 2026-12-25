import en from './locales/en-US.json';
import id from './locales/id-ID.json';

export type MessageKey = keyof typeof en;

/** The tag in its canonical form, or en-US for one Intl cannot use. */
export function safeLocale(tag: string): string {
  try {
    return Intl.getCanonicalLocales(tag.replaceAll('_', '-'))[0] ?? 'en-US';
  } catch {
    return 'en-US';
  }
}

export function translate(locale: string | undefined, key: MessageKey, values: Record<string, string | number> = {}): string {
  const text = (locale?.toLowerCase().startsWith('id') ? id : en)[key];
  return text.replace(/\{(\w+)\}/g, (_, name: string) => String(values[name] ?? ''));
}
