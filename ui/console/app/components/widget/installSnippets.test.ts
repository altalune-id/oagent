// @vitest-environment happy-dom
import { afterEach, describe, expect, it, vi } from 'vitest';
import { start } from '../../../../widget/src/frame/loader';
import { anonymousSnippet, cspDirectives, mintSnippet, signedSnippet } from './installSnippets';

const target = { base: 'https://chat.example.com/oa', tokenUrl: 'https://app.example.com/api/v1/widget-tokens', widget: 'wgtwgtwgtwgtwgtwgtwg2', inElement: false };

// NOTE: happy-dom would fetch a real script tag, so the pasted tag is rebuilt as a plain element for the loader to read.
function pasted(snippet: string): HTMLScriptElement {
  const tag = new DOMParser().parseFromString(snippet, 'text/html').querySelector('script')!;
  const dataset = Object.fromEntries([...tag.attributes].filter(a => a.name.startsWith('data-')).map(a => [a.name.slice(5), a.value]));
  return { src: tag.getAttribute('src')!, nonce: '', dataset, getAttribute: (name: string) => tag.getAttribute(name) } as unknown as HTMLScriptElement;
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
    for (const snippet of [anonymousSnippet(hostile, 'script'), anonymousSnippet(hostile, 'page')]) {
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
