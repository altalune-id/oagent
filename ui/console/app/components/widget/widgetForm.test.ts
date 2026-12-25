import { create } from '@bufbuild/protobuf';
import { describe, expect, it } from 'vitest';
import { WidgetConfigSchema, WidgetFont, WidgetLayout, WidgetSide } from '#gen/widget/v1/widget_pb';
import { contrastProblems, formFrom, originsFrom, toSettings, worstCaseCents } from './widgetForm';

const effective = create(WidgetConfigSchema, {
  layout: WidgetLayout.BUBBLE,
  side: WidgetSide.RIGHT,
  edgeOffset: 20,
  theme: {
    light: { accent: '#18181b', surface: '#ffffff', text: '#18181b' },
    dark: { accent: '#f4f4f5', surface: '#1c1c1f', text: '#f4f4f5' },
    radius: 16,
    font: WidgetFont.SITE,
  },
});

const widget = {
  name: 'Help',
  enabled: true,
  allowAnonymous: true,
  allowSigned: false,
  directLink: false,
  allowedOrigins: ['https://a.example.com', 'https://b.example.com'],
  dailyRunCap: 200,
  config: create(WidgetConfigSchema, { launcherText: 'Ask', texts: { 'id-ID': { title: 'Toko', suggestions: ['Halo'] } } }),
  effectiveConfig: effective,
};

describe('originsFrom', () => {
  it('reads one address per line and drops blanks and repeats', () => {
    expect(originsFrom(' https://a.example.com \n\nhttps://b.example.com\nhttps://a.example.com\n')).toEqual(['https://a.example.com', 'https://b.example.com']);
  });
});

describe('the widget form', () => {
  it('sends back every stored setting it read, so a save resets nothing', () => {
    const sent = toSettings(formFrom(widget));
    expect(sent.name).toBe('Help');
    expect(sent.allowedOrigins).toEqual(widget.allowedOrigins);
    expect(sent.dailyRunCap).toBe(200);
    expect(sent.config).toMatchObject({ launcherText: 'Ask', texts: { 'id-ID': { title: 'Toko', suggestions: ['Halo'] } } });
    expect(sent.config?.theme).toBeUndefined();
    expect(sent.config?.layout).toBe(WidgetLayout.UNSPECIFIED);
  });

  it('keeps an unchanged recommended color unset and sends a changed one', () => {
    const form = formFrom(widget);
    expect(form.light.accent).toBe('#18181b');
    form.light.accent = '#1F5C4A';
    form.radius = 8;
    const theme = toSettings(form).config?.theme;
    expect(theme?.light?.accent).toBe('#1F5C4A');
    expect(theme?.light?.surface).toBe('');
    expect(theme?.radius).toBe(8);
  });

  it('sends no empty language and no empty suggestion', () => {
    const form = formFrom(widget);
    form.texts['id-ID'] = { title: '', greeting: '', lead: '', suggestions: ['', '', '', ''] };
    form.texts['en-US'].suggestions = ['One', '', 'Two', ''];
    expect(toSettings(form).config?.texts).toMatchObject({ 'en-US': { title: '', greeting: '', lead: '', suggestions: ['One', 'Two'] } });
  });

  it('sends no cap for a blank or wrong one', () => {
    const form = formFrom(widget);
    for (const cap of ['', '0', 'abc', '1.5']) {
      form.cap = cap;
      expect(toSettings(form).dailyRunCap).toBeUndefined();
    }
  });
});

describe('worstCaseCents', () => {
  it('is the cap times the cost limit, and unknown without both', () => {
    expect(worstCaseCents('200', 5)).toBe(1000);
    expect(worstCaseCents('', 5)).toBeNull();
    expect(worstCaseCents('200', 0)).toBeNull();
  });
});

describe('contrastProblems', () => {
  it('names text under 7 to 1 and an accent under 3 to 1', () => {
    expect(contrastProblems({ accent: '#18181b', surface: '#ffffff', text: '#18181b' })).toEqual([]);
    expect(contrastProblems({ accent: '#eeeeee', surface: '#ffffff', text: '#777777' })).toEqual(['text', 'accent']);
    expect(contrastProblems({ accent: 'nope', surface: '#ffffff', text: '#000000' })).toEqual([]);
  });
});
