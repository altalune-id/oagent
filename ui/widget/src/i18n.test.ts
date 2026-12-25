import { describe, expect, it } from 'vitest';
import { safeLocale, translate } from './i18n';
import en from './locales/en-US.json';
import id from './locales/id-ID.json';

describe('translate', () => {
  it('has the same keys in both locales', () => {
    expect(Object.keys(id)).toEqual(Object.keys(en));
  });

  it('picks the language of the locale', () => {
    expect(translate('id', 'toolDone')).toBe('Selesai');
    expect(translate('id-ID', 'toolRunning')).toBe('Sedang diproses');
    expect(translate('fr-FR', 'toolFailed')).toBe('That didn’t work');
    expect(translate(undefined, 'toolDone')).toBe('Done');
  });
});

describe('a tag with underscores', () => {
  it.each([['id_ID', 'id-ID'], ['en_US', 'en-US'], ['not a tag', 'en-US']])('reads %s as %s', (tag, want) => {
    expect(safeLocale(tag)).toBe(want);
  });
});
