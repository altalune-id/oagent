import { describe, expect, it } from 'vitest';
import { onColor, resolveLook, themeProperties } from './theme';

describe('resolveLook', () => {
  it('has recommended values for an empty config', () => {
    const look = resolveLook({});
    expect(look).toMatchObject({ layout: 'bubble', side: 'right', edge: 20, radius: 16, font: 'site', logo: undefined });
    expect(look.light).toEqual({ accent: '#18181b', surface: '#ffffff', text: '#18181b' });
  });

  it('takes valid values, the later layer winning', () => {
    const look = resolveLook(
      { layout: 'panel', side: 'left', edge_offset: 0, launcher_text: 'Help', logo_url: 'https://a.example/l.png', theme: { radius: 8, font: 'system', light: { accent: '#1F5C4A' }, dark: { text: '#000000' } } },
      { theme: { radius: 4 }, layout: 'page' },
    );
    expect(look).toMatchObject({ layout: 'page', side: 'left', edge: 0, radius: 4, font: 'system', launcherText: 'Help', logo: 'https://a.example/l.png' });
    expect(look.light.accent).toBe('#1F5C4A');
    expect(look.light.surface).toBe('#ffffff');
    expect(look.dark.text).toBe('#000000');
  });

  it.each([
    ['a named color', { theme: { light: { accent: 'red' } } }],
    ['a color with more css', { theme: { light: { accent: '#000000;} *{x:y' } } }],
    ['a url', { theme: { light: { surface: 'url(https://evil.example)' } } }],
    ['a radius too large', { theme: { radius: 25 } }],
    ['a radius with a unit', { theme: { radius: '8px' } }],
    ['a font list', { theme: { font: 'Arial; }' } }],
    ['an unknown layout', { layout: 'huge' }],
    ['a negative offset', { edge_offset: -1 }],
    ['an http logo', { logo_url: 'http://a.example/l.png' }],
    ['a data logo', { logo_url: 'data:image/png;base64,x' }],
    ['a mailto logo', { logo_url: 'mailto:a@b.example' }],
  ])('refuses %s', (_, config) => {
    expect(resolveLook(config)).toEqual(resolveLook({}));
  });

  it('keeps texts to strings of the allowed length', () => {
    const look = resolveLook({ texts: { 'en-US': { title: 'T', greeting: 'x'.repeat(81), lead: 5, suggestions: ['a', '', 'b', 'c', 'd', 'e'] } } });
    expect(look.texts['en-US']).toEqual({ title: 'T', suggestions: ['a', 'b', 'c', 'd'] });
  });
});

describe('themeProperties', () => {
  it('picks the scheme and a readable color on the accent', () => {
    const look = resolveLook({});
    expect(themeProperties(look, 'dark')).toMatchObject({ '--oa-accent': '#f4f4f5', '--oa-on-accent': '#18181b', '--oa-surface': '#1c1c1f', '--oa-radius': '16px', '--oa-font': 'inherit' });
    expect(themeProperties(look, 'light')['--oa-on-accent']).toBe('#ffffff');
    expect(onColor('#ffff00')).toBe('#18181b');
  });
});
