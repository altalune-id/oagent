// @vitest-environment happy-dom
import { mount } from '@vue/test-utils';
import { describe, expect, it } from 'vitest';
import { defineComponent, h } from 'vue';
import { safeUrl } from './links';
import { renderMarkdown } from './markdown';

function render(source: string): string {
  return mount(defineComponent({ setup: () => () => h('div', renderMarkdown(source)) })).element.innerHTML;
}

function dom(source: string): HTMLElement {
  const root = document.createElement('div');
  root.innerHTML = render(source);
  return root;
}

describe('safeUrl', () => {
  it('allows https and mailto only', () => {
    expect(safeUrl('https://a.example/x?y=1')).toBe('https://a.example/x?y=1');
    expect(safeUrl('mailto:help@a.example')).toBe('mailto:help@a.example');
  });

  it.each([
    'javascript:alert(1)',
    'JAVASCRIPT:alert(1)',
    ' javascript:alert(1)',
    'java\tscript:alert(1)',
    'data:text/html,x',
    'vbscript:x',
    'http://a.example',
    '//a.example',
    '/path',
    'https://good.example@evil.example',
    'https://u:p@a.example',
    '',
    42,
    undefined,
  ])('refuses %j', (value) => {
    expect(safeUrl(value)).toBeUndefined();
  });
});

describe('renderMarkdown', () => {
  it('renders the plain subset', () => {
    expect(render('Hello **bold** and *it* `x<y`\nnext line\n\nSecond'))
      .toBe('<p>Hello <strong>bold</strong> and <em>it</em> <code>x&lt;y</code><br>next line</p><p>Second</p>');
    expect(render('# Title\n- a\n- b\n\n1. one\n2) two'))
      .toBe('<p><strong>Title</strong></p><ul><li>a</li><li>b</li></ul><ol><li>one</li><li>two</li></ol>');
    expect(render('```js\n<script>\n**no**\n```')).toBe('<pre><code>&lt;script&gt;\n**no**</code></pre>');
    expect(render('```\nopen')).toBe('<pre><code>open</code></pre>');
    expect(render('3. three')).toBe('<ol start="3"><li>three</li></ol>');
  });

  it('shows raw HTML as text', () => {
    const root = dom('<img src=x onerror=alert(1)> <script>alert(1)</script>\n\n<a href="javascript:x">x</a>');
    expect(root.querySelector('img, script, a')).toBeNull();
    expect(root.textContent).toContain('<img src=x onerror=alert(1)>');
  });

  it('never loads an image', () => {
    const root = dom('![a cat](https://evil.example/track.png)');
    expect(root.querySelector('img, a')).toBeNull();
    expect(root.textContent).toBe('a cat');
  });

  it('links https and mailto with a safe rel', () => {
    const links = [...dom('[docs](https://a.example/d) see https://a.example/x. [mail](mailto:a@b.example)').querySelectorAll('a')];
    expect(links.map(a => a.getAttribute('href'))).toEqual(['https://a.example/d', 'https://a.example/x', 'mailto:a@b.example']);
    for (const a of links) {
      expect(a.getAttribute('rel')).toBe('noopener noreferrer nofollow');
      expect(a.getAttribute('target')).toBe('_blank');
    }
  });

  it('keeps an unsafe link as its text', () => {
    for (const source of ['[click](javascript:alert)', '[click](http://a.example)', '[click](data:x)', '[click](https://a@evil.example)']) {
      const root = dom(source);
      expect(root.querySelector('a')).toBeNull();
      expect(root.textContent).toBe('click');
    }
  });

  it('stays fast on hostile input', () => {
    const start = performance.now();
    render(`${'['.repeat(20_000)}\n${'**a '.repeat(8000)}\n${'*'.repeat(20_000)}`);
    expect(performance.now() - start).toBeLessThan(2000);
  });
});
