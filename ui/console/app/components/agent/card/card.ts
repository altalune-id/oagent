// The server's card rules (internal/kernel/toolcard), mirrored so the preview shows what visitors will get.
import type { DescField } from '@bufbuild/protobuf';
import type { FieldIssues } from '#base/lib/validation/violations';
import type { CardConfig, CardField, CardLink } from '~/components/agent/configure/agentConfig';
import { create, getOption } from '@bufbuild/protobuf';
import { checkRequest } from '#base/lib/validation/violations';
import { ToolCardActionSchema, ToolCardFieldSchema, ToolCardSchema } from '#gen/agent/v1/agent_pb';
import { field as protoRules } from '#gen/buf/validate/validate_pb';

// NOTE: the server's caps that the proto does not carry.
const maxRows = 20;
const maxValue = 200;
const maxLabel = 60;
const maxURL = 2048;
const maxResult = 64 * 1024;
const maxListed = 200;

const pointer = /^(?:\/(?:[^~/]|~[01])*)+$/;
const decimal = /^-?(?:0|[1-9]\d*)(?:\.\d+)?$/;
const currency = /^[A-Z]{3}$/;
const hostName = /^[a-z0-9](?:[a-z0-9-]*[a-z0-9])?(?:\.[a-z0-9](?:[a-z0-9-]*[a-z0-9])?)+$/;

export interface PreviewValue {
  label: string;
  kind: string;
  value: string;
  currency: string;
}

export interface PreviewRow {
  name: string;
  fields: PreviewValue[];
}

export interface PreviewLink {
  label: string;
  url: string;
  host: string;
}

export interface PreviewCard {
  layout: string;
  title: string;
  fields: PreviewValue[];
  columns: string[];
  rows: PreviewRow[];
  more: number;
  empty: string;
  links: PreviewLink[];
}

function protoLimit(desc: DescField, key: 'maxLen' | 'maxItems'): number {
  return Number((getOption(desc, protoRules).type.value as unknown as Record<typeof key, bigint>)[key]);
}

export const cardLimits = {
  title: protoLimit(ToolCardSchema.field.title, 'maxLen'),
  empty: protoLimit(ToolCardSchema.field.empty, 'maxLen'),
  fields: protoLimit(ToolCardSchema.field.fields, 'maxItems'),
  links: protoLimit(ToolCardSchema.field.actions, 'maxItems'),
  fieldLabel: protoLimit(ToolCardFieldSchema.field.label, 'maxLen'),
  linkLabel: protoLimit(ToolCardActionSchema.field.label, 'maxLen'),
};

// NumberText keeps a number as the sample wrote it.
class NumberText {
  constructor(readonly text: string) {}
}

export function cardIssues(card: CardConfig): FieldIssues {
  const out: FieldIssues = {};
  const add = (at: string, reason: string) => {
    out[at] ??= { reason };
  };
  for (const [at, issue] of Object.entries(checkRequest(ToolCardSchema, create(ToolCardSchema, card)))) {
    out[at.replace(/_([a-z])/g, (_, c: string) => c.toUpperCase())] = issue;
  }
  // NOTE: an input left empty is missing, whatever length rule caught it first.
  const needed = (at: string, value: string) => {
    if (!value.trim()) {
      out[at] = { reason: 'required' };
    }
  };
  const path = (at: string, value: string) => {
    if (value && !pointer.test(value)) {
      add(at, 'invalid_format');
    }
  };
  if (card.title && card.titlePath) {
    add('title', 'invalid');
  }
  path('titlePath', card.titlePath);
  if (card.layout === 'detail' && (card.rows || card.rowName || card.empty)) {
    add('rows', 'not_allowed');
  }
  path('rows', card.rows);
  path('rowName', card.rowName);
  if (!card.fields.length) {
    add('fields', 'required');
  }
  card.fields.forEach((f, i) => {
    const at = `fields[${i}]`;
    needed(`${at}.label`, f.label);
    needed(`${at}.path`, f.path);
    path(`${at}.path`, f.path);
    if (f.kind !== 'money') {
      if (f.currency || f.currencyPath) {
        add(`${at}.currency`, 'not_allowed');
      }
      return;
    }
    if (!f.currency === !f.currencyPath) {
      add(`${at}.currency`, 'required');
    } else if (f.currency && !currency.test(f.currency)) {
      add(`${at}.currency`, 'invalid_format');
    }
    path(`${at}.currencyPath`, f.currencyPath);
  });
  card.actions.forEach((a, i) => {
    needed(`actions[${i}].label`, a.label);
    needed(`actions[${i}].path`, a.path);
    path(`actions[${i}].path`, a.path);
    if (a.hosts.some(h => !hostName.test(h))) {
      add(`actions[${i}].hosts`, 'invalid_format');
    }
  });
  return out;
}

const tooBig = (sample: string) => new TextEncoder().encode(sample).length > maxResult;

function parse(sample: string): unknown {
  if (tooBig(sample)) {
    return undefined;
  }
  try {
    const doc: unknown = JSON.parse(sample, (_, value, context?: { source: string }) => (typeof value === 'number' ? new NumberText(context?.source ?? String(value)) : value));
    return doc && typeof doc === 'object' && !(doc instanceof NumberText) ? doc : undefined;
  } catch {
    return undefined;
  }
}

function lookup(doc: unknown, path: string): unknown {
  if (!path) {
    return doc;
  }
  let node = doc;
  for (const raw of path.slice(1).split('/')) {
    const part = raw.replaceAll('~1', '/').replaceAll('~0', '~');
    if (Array.isArray(node)) {
      node = /^(?:0|[1-9]\d*)$/.test(part) ? node[Number(part)] : undefined;
    } else if (node && typeof node === 'object' && !(node instanceof NumberText) && Object.hasOwn(node, part)) {
      node = (node as Record<string, unknown>)[part];
    } else {
      return undefined;
    }
  }
  return node;
}

function scalar(v: unknown): string | undefined {
  if (typeof v === 'string') {
    return v;
  }
  if (typeof v === 'boolean') {
    return String(v);
  }
  return v instanceof NumberText && decimal.test(v.text) ? v.text : undefined;
}

// SECURITY: values stay plain text; control and direction characters that could disguise them are dropped.
function plain(s: string, limit: number): string {
  const clean = s.replace(/[\p{Cc}\p{Bidi_Control}]/gu, c => (c === '\n' || c === '\t' ? c : '')).trim();
  const runes = [...clean];
  return runes.length <= limit ? clean : `${runes.slice(0, limit - 1).join('')}…`;
}

const textAt = (doc: unknown, path: string) => plain(scalar(lookup(doc, path)) ?? '', maxValue);

function isDate(s: string): boolean {
  const m = /^(\d{4})-(\d\d)-(\d\d)(?:T(?:[01]\d|2[0-3]):[0-5]\d:[0-5]\d(?:\.\d+)?(?:Z|[+-]\d\d:\d\d))?$/.exec(s);
  if (!m) {
    return false;
  }
  const [y, month, day] = [Number(m[1]), Number(m[2]), Number(m[3])];
  const at = new Date(Date.UTC(y, month - 1, day));
  return at.getUTCMonth() === month - 1 && at.getUTCDate() === day;
}

function valueOf(doc: unknown, f: CardField): PreviewValue {
  const out = { label: plain(f.label, maxLabel), kind: f.kind, value: '', currency: f.currency };
  const at = lookup(doc, f.path);
  if (f.kind === 'number' || f.kind === 'money') {
    const digits = at instanceof NumberText ? at.text : typeof at === 'string' ? at : '';
    out.value = digits.length <= maxValue && decimal.test(digits) ? digits : '';
  } else if (f.kind === 'date') {
    out.value = typeof at === 'string' && isDate(at) ? at : '';
  } else {
    out.value = plain(scalar(at) ?? '', maxValue);
  }
  if (f.currencyPath) {
    const code = lookup(doc, f.currencyPath);
    out.currency = typeof code === 'string' && currency.test(code) ? code : '';
    if (!out.currency) {
      out.value = '';
    }
  }
  return out;
}

// SECURITY: the link is judged on its written parts, the way the server judges it.
function linkOf(doc: unknown, a: CardLink): PreviewLink | undefined {
  const raw = lookup(doc, a.path);
  if (typeof raw !== 'string' || raw.length > maxURL || /[^\x21-\x7E]|\\/.test(raw)) {
    return undefined;
  }
  const m = /^https:\/\/([^/?#]*)([/?#].*)?$/i.exec(raw);
  const authority = m && /^([^@:]+)(?::(?:443)?)?$/.exec(m[1]!);
  const host = authority?.[1]!.toLowerCase();
  return host && a.hosts.includes(host) ? { label: plain(a.label, maxLabel), url: `https://${host}${m![2] ?? ''}`, host } : undefined;
}

// bindCard fills the card from a sample result, or null where visitors would get no card.
export function bindCard(card: CardConfig, sample: string): PreviewCard | null {
  const doc = Object.keys(cardIssues(card)).length ? undefined : parse(sample);
  if (doc === undefined) {
    return null;
  }
  const out: PreviewCard = {
    layout: card.layout,
    title: card.titlePath ? textAt(doc, card.titlePath) : plain(card.title, maxLabel),
    fields: [],
    columns: card.layout === 'table' ? card.fields.map(f => plain(f.label, maxLabel)) : [],
    rows: [],
    more: 0,
    empty: '',
    links: card.actions.map(a => linkOf(doc, a)).filter(link => link !== undefined),
  };
  if (card.layout === 'detail') {
    out.fields = card.fields.map(f => valueOf(doc, f)).filter(v => v.value);
    return out.fields.length || (card.titlePath && out.title) || out.links.length ? out : null;
  }
  const rows = lookup(doc, card.rows);
  if (!Array.isArray(rows)) {
    return null;
  }
  if (!rows.length) {
    out.empty = plain(card.empty, maxValue);
  }
  out.more = Math.max(rows.length - maxRows, 0);
  out.rows = rows.slice(0, maxRows).map(r => ({ name: card.rowName ? textAt(r, card.rowName) : '', fields: card.fields.map(f => valueOf(r, f)) }));
  const filled = out.rows.some(r => r.name || r.fields.some(v => v.value));
  return filled || (!rows.length && out.empty) ? out : null;
}

export interface SampleValue {
  name: string;
  path: string;
  example: string;
}

export interface SampleValues {
  readable: boolean;
  tooBig: boolean;
  values: SampleValue[];
  arrays: SampleValue[];
  // rowValues are relative to one row of the array at the rows path, read from its first row.
  rowValues: SampleValue[];
}

function walk(node: unknown, names: string[], path: string, values: SampleValue[], arrays: SampleValue[]) {
  if (values.length >= maxListed) {
    return;
  }
  const name = names.join(' › ');
  const example = scalar(node);
  if (example !== undefined) {
    values.push({ name, path, example: plain(example, maxLabel) });
    return;
  }
  if (Array.isArray(node)) {
    arrays.push({ name, path, example: String(node.length) });
    // NOTE: the first item stands for the rest.
    if (node.length) {
      walk(node[0], [...names, '1'], `${path}/0`, values, arrays);
    }
    return;
  }
  if (node && typeof node === 'object' && !(node instanceof NumberText)) {
    for (const [key, child] of Object.entries(node)) {
      walk(child, [...names, key], `${path}/${key.replaceAll('~', '~0').replaceAll('/', '~1')}`, values, arrays);
    }
  }
}

// listValues names what a sample holds, so a path is picked and not typed.
export function listValues(sample: string, rows: string): SampleValues {
  const out: SampleValues = { readable: false, tooBig: tooBig(sample), values: [], arrays: [], rowValues: [] };
  const doc = parse(sample);
  if (doc === undefined) {
    return out;
  }
  out.readable = true;
  walk(doc, [], '', out.values, out.arrays);
  const list = lookup(doc, rows);
  if (Array.isArray(list) && list.length) {
    walk(list[0], [], '', out.rowValues, []);
  }
  return out;
}
