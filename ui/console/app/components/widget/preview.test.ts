// @vitest-environment happy-dom
import { fromJson } from '@bufbuild/protobuf';
import { describe, expect, it, vi } from 'vitest';
import { WidgetConfigSchema, WidgetSchema } from '#gen/widget/v1/widget_pb';
import links from '../../../../../internal/widget/testdata/links.json';
import golden from '../../../../../internal/widget/testdata/public_config.json';
import { desktopFrame, memoryStorage, phoneFrame, previewConfig, previewFetch, previewProblems } from './preview';
import { formFrom } from './widgetForm';

function form() {
  const config = fromJson(WidgetConfigSchema, golden.input);
  return formFrom({ ...fromJson(WidgetSchema, {}), config, effectiveConfig: config });
}

describe('the preview\'s config', () => {
  it('is what the server\'s public route would answer for the same settings', () => {
    expect(previewConfig(form())).toEqual(golden.public);
  });

  it('refuses nothing in a valid form', () => {
    expect(previewProblems(form())).toEqual([]);
  });

  it('names each value the server would refuse', () => {
    const bad = form();
    bad.light.accent = 'red';
    bad.launcherText = 'x'.repeat(25);
    bad.privacyUrl = 'http://example.com';
    bad.contactUrl = 'mailto:';
    bad.signInUrl = 'https://exa mple.com';
    bad.logoUrl = 'mailto:a@example.com';
    expect(previewProblems(bad).sort()).toEqual(['color', 'contact_url', 'launcher_text', 'logo_url', 'privacy_url', 'sign_in_url']);
  });
});

describe('the preview\'s link rule, on the server\'s own cases', () => {
  const refused = (field: 'privacyUrl' | 'contactUrl', value: string) => {
    const f = form();
    f[field] = value;
    return previewProblems(f).length > 0;
  };

  it('takes every link the server takes', () => {
    expect(links.ok.filter(v => refused('privacyUrl', v))).toEqual([]);
    expect([...links.ok, ...links.contact_only].filter(v => refused('contactUrl', v))).toEqual([]);
  });

  it('refuses every link the server refuses', () => {
    // NOTE: the form trims a link before it is sent, so outer space never reaches the server.
    const sent = (v: string) => v === v.trim();
    expect([...links.bad, ...links.contact_only].filter(v => sent(v) && !refused('privacyUrl', v))).toEqual([]);
    expect([...links.bad, ...links.contact_bad].filter(v => sent(v) && !refused('contactUrl', v))).toEqual([]);
  });
});

describe('the preview\'s fetch', () => {
  const answer = { enabled: true };
  const wrapped = () => {
    const real = vi.fn().mockResolvedValue(new Response('{}'));
    return { real, fetch: previewFetch('https://c.example.com/oa', 'wgt', () => answer, real) };
  };

  it('answers the config of this widget itself, past the server', async () => {
    const { real, fetch } = wrapped();
    const response = await fetch('https://c.example.com/oa/api/v1/widget/wgt/config', { method: 'GET' });
    expect(await response.json()).toEqual(answer);
    expect(real).not.toHaveBeenCalled();
  });

  it.each([
    ['https://c.example.com/oa/api/v1/widget/other/config', 'GET'],
    ['https://elsewhere.example.com/oa/api/v1/widget/wgt/config', 'GET'],
    ['https://c.example.com/oa/api/v1/widget/wgt/config', 'POST'],
    ['https://c.example.com/oa/api/v1/widget/wgt/session', 'GET'],
  ])('passes %s %s on unchanged', async (url, method) => {
    const { real, fetch } = wrapped();
    const init = { method, headers: { Authorization: 'Bearer wst_x' } };
    await fetch(url, init);
    expect(real).toHaveBeenCalledExactlyOnceWith(url, init);
  });
});

describe('the preview\'s storage', () => {
  it('keeps what the widget writes in memory only', () => {
    const before = localStorage.length;
    const storage = memoryStorage();
    storage.setItem('a', '1');
    expect([storage.getItem('a'), storage.length, storage.key(0), storage.getItem('b'), storage.key(9)]).toEqual(['1', 1, 'a', null, null]);
    storage.removeItem('a');
    storage.setItem('b', '2');
    storage.clear();
    expect(storage.length).toBe(0);
    expect(localStorage.length).toBe(before);
  });
});

describe('the preview\'s frame', () => {
  it('fits a 1024 px page into a narrow card', () => {
    expect(desktopFrame({ width: 512, height: 340 })).toEqual({ width: '1024px', height: '680px', transform: 'scale(0.5)', top: '0px' });
  });

  it('is the stage itself where a desktop page fits', () => {
    expect(desktopFrame({ width: 1360, height: 700 })).toEqual({ width: '1360px', height: '700px', transform: 'scale(1)', top: '0px' });
  });

  it('keeps the shape of a page in a tall narrow stage, in the middle', () => {
    expect(desktopFrame({ width: 256, height: 600 })).toEqual({ width: '1024px', height: '800px', transform: 'scale(0.25)', top: '200px' });
  });

  it('is never bigger than a phone or its stage', () => {
    expect(phoneFrame({ width: 1360, height: 900 })).toEqual({ width: '390px', height: '844px' });
    expect(phoneFrame({ width: 320, height: 500 })).toEqual({ width: '320px', height: '500px' });
  });
});
