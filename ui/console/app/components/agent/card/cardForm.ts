import type { SampleValue } from './card';
import type { CardConfig, CardField, CardLink } from '~/components/agent/configure/agentConfig';

export interface LinkForm {
  label: string;
  path: string;
  hosts: string;
}

export interface CardForm {
  layout: string;
  titleFrom: 'fixed' | 'result';
  title: string;
  titlePath: string;
  rows: string;
  rowName: string;
  empty: string;
  fields: CardField[];
  actions: LinkForm[];
}

export const emptyField = (): CardField => ({ label: '', path: '', kind: 'text', currency: '', currencyPath: '' });

export function formOf(card?: CardConfig): CardForm {
  return {
    layout: card?.layout ?? 'detail',
    titleFrom: card?.titlePath ? 'result' : 'fixed',
    title: card?.title ?? '',
    titlePath: card?.titlePath ?? '',
    rows: card?.rows ?? '',
    rowName: card?.rowName ?? '',
    empty: card?.empty ?? '',
    fields: card?.fields.map(f => ({ ...f })) ?? [emptyField()],
    actions: card?.actions.map(a => ({ label: a.label, path: a.path, hosts: a.hosts.join(', ') })) ?? [],
  };
}

// cardFrom is the card the form means: only what its layout and kinds use.
export function cardFrom(form: CardForm): CardConfig {
  const rows = form.layout !== 'detail';
  return {
    layout: form.layout,
    title: form.titleFrom === 'fixed' ? form.title : '',
    titlePath: form.titleFrom === 'result' ? form.titlePath : '',
    rows: rows ? form.rows : '',
    rowName: rows ? form.rowName : '',
    empty: rows ? form.empty : '',
    fields: form.fields.map(f => (f.kind === 'money' ? { ...f, currency: f.currency.toUpperCase() } : { ...f, currency: '', currencyPath: '' })),
    actions: form.actions.map((a): CardLink => ({ label: a.label, path: a.path, hosts: a.hosts.split(/[\s,]+/).filter(Boolean).map(h => h.toLowerCase()) })),
  };
}

// describePick fills what a picked value says about its field and nobody typed yet.
export function describePick(field: CardField, value: SampleValue) {
  field.label ||= value.name.split(' › ').at(-1) ?? '';
  if (field.kind !== 'text') {
    return;
  }
  if (/^-?\d+(?:\.\d+)?$/.test(value.example)) {
    field.kind = 'number';
  } else if (/^\d{4}-\d\d-\d\d/.test(value.example)) {
    field.kind = 'date';
  }
}
