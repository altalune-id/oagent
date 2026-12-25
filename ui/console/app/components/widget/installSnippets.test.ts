// @vitest-environment happy-dom
import { afterEach, describe, expect, it, vi } from 'vitest';
import { start } from '../../../../widget/src/frame/loader';
import { anonymousSnippet, cspDirectives, mintSnippet, signedSnippet } from './installSnippets';

const target = { base: 'https://chat.example.com/oa', tokenUrl: 'https://app.example.com/api/v1/widget-tokens', widget: 'wgtwgtwgtwgtwgtwgtwg2', inElement: false, scriptUrl: '' };
const hosted = { ...target, scriptUrl: 'https://scripts.example.com/oagent/widget/v1/loader.js' };

// NOTE: happy-dom would fetch a real script tag, so the pasted tag is rebuilt as an inert script for the loader to read.
function pasted(snippet: string): HTMLScriptElement {
  const tag = new DOMParser().parseFromString(snippet, 'text/html').querySelector('script')!;
  const script = document.createElement('script');
  script.setAttribute('type', 'text/plain');
  Object.defineProperty(script, 'src', { value: tag.getAttribute('src') });
  for (const { name, value } of [...tag.attributes].filter(a => a.name.startsWith('data-'))) {
    script.setAttribute(name, value);
  }
  return script;
}

afterEach(() => {
  delete (window as { oagentWidget?: unknown }).oagentWidget;
  document.body.innerHTML = '';
  vi.restoreAllMocks();
});

describe('install snippets against the real loader', () => {
  it('loads the bundle from the server for the script form', () => {
    const appended = vi.spyOn(document.head, 'append').mockImplementation(() => {});
    start(pasted(anonymousSnippet(target, 'script')));
    expect((appended.mock.calls[0]![0] as HTMLScriptElement).src).toContain(`${target.base}/widget/v1/inline.js`);
  });

  it('loads the bundle from the scripts host and talks to the server', () => {
    const appended = vi.spyOn(document.head, 'append').mockImplementation(() => {});
    start(pasted(anonymousSnippet(hosted, 'script')));
    expect((appended.mock.calls[0]![0] as HTMLScriptElement).src).toContain('https://scripts.example.com/oagent/widget/v1/inline.js');
  });

  it('frames the widget\'s page for the iframe bubble, in the element of the snippet', () => {
    const inside = { ...target, inElement: true };
    document.body.innerHTML = '<div id="chat"></div>';
    // NOTE: the frame is caught before it joins the page, where happy-dom would try to load it.
    const appended = vi.spyOn(document.querySelector('#chat')!, 'append').mockImplementation(() => {});
    vi.spyOn(HTMLIFrameElement.prototype, 'src', 'set').mockImplementation(function (this: HTMLIFrameElement, value: string) {
      this.dataset.src = value;
    });
    start(pasted(anonymousSnippet(inside, 'frame')));
    expect((appended.mock.calls[0]![0] as HTMLIFrameElement).dataset.src).toBe(`${target.base}/embed/${target.widget}#loader`);
  });

  it('starts nothing for signed users until the page calls init, so async is off', () => {
    const snippet = signedSnippet(target, 'script');
    expect(snippet).toContain('data-manual');
    expect(snippet).not.toContain('async src');
    expect(snippet.split('\n')[0]).toBe('<script');
    const appended = vi.spyOn(document.head, 'append').mockImplementation(() => {});
    start(pasted(snippet));
    expect(appended).not.toHaveBeenCalled();
    (window as unknown as { oagentWidget: { init: (o: object) => void } }).oagentWidget.init({ getToken: async () => 'wst_x' });
    expect(appended).toHaveBeenCalledOnce();
  });
});

describe('install snippets', () => {
  it('keeps the loader tag as it is without a scripts address', () => {
    expect(anonymousSnippet(target, 'script')).toBe([
      '<script async',
      `  src="${target.base}/widget/v1/loader.js"`,
      `  data-key="${target.widget}"`,
      '></script>',
    ].join('\n'));
  });

  it('takes the loader from the scripts address and names the server in data-api', () => {
    const tag = [`  src="${hosted.scriptUrl}"`, `  data-api="${target.base}"`, `  data-key="${target.widget}"`];
    expect(anonymousSnippet(hosted, 'script')).toBe(['<script async', ...tag, '></script>'].join('\n'));
    expect(anonymousSnippet(hosted, 'frame')).toBe(['<script async', ...tag, '  data-form="iframe"', '></script>'].join('\n'));
    expect(signedSnippet(hosted, 'script')).toContain(['<script', ...tag, '  data-manual', '></script>'].join('\n'));
  });

  it('leaves the page iframe, the direct link and the token example alone with a scripts address', () => {
    expect(anonymousSnippet(hosted, 'page')).toBe(anonymousSnippet(target, 'page'));
    expect(anonymousSnippet(hosted, 'link')).toBe(anonymousSnippet(target, 'link'));
    expect(mintSnippet(hosted)).toBe(mintSnippet(target));
  });

  it('gives the page iframe and the direct link the widget\'s page', () => {
    expect(anonymousSnippet(target, 'page')).toContain(`src="${target.base}/embed/${target.widget}"`);
    expect(anonymousSnippet(target, 'link')).toBe(`${target.base}/embed/${target.widget}`);
  });

  it('mints at the address the server takes API calls on, not the embed host', () => {
    expect(mintSnippet(target)).toContain(`fetch("${target.tokenUrl}"`);
    expect(mintSnippet(target)).toContain(`widget: "${target.widget}"`);
  });

  it('keeps a value from leaving its attribute or its string', () => {
    const hostile = { ...target, base: 'https://x.test/"><script>alert(1)</script>', widget: '"</script>', tokenUrl: 'https://x.test/"</script>' };
    for (const snippet of [anonymousSnippet({ ...hostile, scriptUrl: hostile.base }, 'script'), anonymousSnippet(hostile, 'script'), anonymousSnippet(hostile, 'page')]) {
      expect(snippet).not.toContain('<script>alert');
      expect(snippet).not.toContain('""');
    }
    expect(mintSnippet(hostile)).not.toContain('</script>');
  });

  it('names the directives each form needs on a site with a content security policy', () => {
    expect(cspDirectives('script')).toEqual(['script-src', 'connect-src']);
    expect(cspDirectives('frame')).toEqual(['script-src', 'frame-src']);
    expect(cspDirectives('page')).toEqual(['frame-src']);
    expect(cspDirectives('link')).toEqual([]);
  });
});
