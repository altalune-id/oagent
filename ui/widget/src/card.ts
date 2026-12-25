import { safeLocale } from './i18n';
import { safeUrl } from './links';

export interface CardValue { label: string; kind: string; value: string; currency?: string; }
export interface CardRow { name: string; fields: readonly CardValue[]; }
export interface CardLink { label: string; url: string; host: string; }
export interface CardData {
  component: 'DetailCard' | 'ListCard' | 'TableCard';
  title: string;
  fields: readonly CardValue[];
  columns: readonly string[];
  rows: readonly CardRow[];
  more: number;
  empty: string;
  links: readonly CardLink[];
}
export interface Card { data?: CardData; fallback: string; }

const catalog = 'urn:oagent:cards:v1';
const components = ['DetailCard', 'ListCard', 'TableCard'];
const decimal = /^-?(?:0|[1-9]\d*)(?:\.\d+)?$/;
const day = /^\d{4}-\d\d-\d\d$/;

const str = (value: unknown): string => (typeof value === 'string' ? value : '');
const list = (value: unknown): unknown[] => (Array.isArray(value) ? value : []);
const record = (value: unknown): Record<string, unknown> => (typeof value === 'object' && value !== null ? value as Record<string, unknown> : {});

function values(value: unknown): CardValue[] {
  return list(value).map(record).map(v => ({
    label: str(v.label),
    kind: str(v.kind),
    value: str(v.value),
    currency: str(v.currency) || undefined,
  }));
}

// SECURITY: only an https link is kept, and the host shown is the link's own.
function linksOf(value: unknown): CardLink[] {
  return list(value).map(record).flatMap((link) => {
    const url = safeUrl(link.url);
    return url?.startsWith('https:') ? [{ label: str(link.label), url, host: new URL(url).host }] : [];
  });
}

function dataOf(operation: unknown): CardData | undefined {
  const { version, createSurface } = record(operation);
  const surface = record(createSurface);
  const root = record(list(surface.components)[0]);
  if (version !== '1.0' || surface.catalogId !== catalog || !components.includes(str(root.component))) {
    return undefined;
  }
  return {
    component: root.component as CardData['component'],
    title: str(root.title),
    fields: values(root.fields),
    columns: list(root.columns).map(str),
    rows: list(root.rows).map(record).map(row => ({ name: str(row.name), fields: values(row.fields) })),
    more: Number.isInteger(root.more) ? root.more as number : 0,
    empty: str(root.empty),
    links: linksOf(root.actions),
  };
}

/** The card of one activity content; an unknown one keeps only its plain text. */
export function readCard(content: unknown): Card | undefined {
  const { fallback, a2ui_operations: operations } = record(content);
  const data = dataOf(list(operations)[0]);
  if (data) {
    return { data, fallback: str(fallback) };
  }
  return str(fallback) ? { fallback: str(fallback) } : undefined;
}

function number({ value, kind, currency }: CardValue, locale: string): string {
  // NOTE: past 15 digits a float would change them.
  if (!decimal.test(value) || value.replace(/[-.]/g, '').length > 15) {
    return currency && kind === 'money' ? `${currency} ${value}` : value;
  }
  let digits = value.split('.')[1]?.length ?? 0;
  const money: Intl.NumberFormatOptions = kind === 'money' && currency ? { style: 'currency', currency } : {};
  if (money.currency && digits) {
    digits = Math.max(digits, new Intl.NumberFormat(locale, money).resolvedOptions().maximumFractionDigits ?? 0);
  }
  return new Intl.NumberFormat(locale, { ...money, minimumFractionDigits: digits, maximumFractionDigits: digits }).format(Number(value));
}

function date(value: string, locale: string): string {
  const at = new Date(value);
  if (Number.isNaN(at.getTime())) {
    return value;
  }
  // NOTE: a date without a time is that day everywhere.
  const options: Intl.DateTimeFormatOptions = day.test(value)
    ? { dateStyle: 'medium', timeZone: 'UTC' }
    : { dateStyle: 'medium', timeStyle: 'short' };
  return new Intl.DateTimeFormat(locale, options).format(at);
}

export function formatValue(value: CardValue, locale: string): string {
  if (!value.value) {
    return '';
  }
  try {
    if (value.kind === 'number' || value.kind === 'money') {
      return number(value, safeLocale(locale));
    }
    return value.kind === 'date' ? date(value.value, safeLocale(locale)) : value.value;
  } catch {
    return value.value;
  }
}
