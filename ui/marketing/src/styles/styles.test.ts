import { readFileSync } from 'node:fs';
import { resolve } from 'node:path';
import { describe, expect, it } from 'vite-plus/test';

interface Block {
  selector: string;
  body: string;
  parents: string[];
}

const read = (name: string) => readFileSync(resolve(import.meta.dirname, name), 'utf8').replace(/\/\*[\s\S]*?\*\//g, '');
const squash = (value: string) => value.replace(/\s+/g, ' ').replace(/["']/g, '"').trim();

function blocks(css: string): Block[] {
  const found: Block[] = [];
  const stack: { selector: string, start: number }[] = [];
  let last = 0;
  for (let i = 0; i < css.length; i++) {
    if (css[i] === '{') {
      stack.push({ selector: squash(css.slice(last, i).split(/[;}]/).at(-1)!), start: i + 1 });
      last = i + 1;
    } else if (css[i] === '}') {
      const block = stack.pop()!;
      found.push({ selector: block.selector, body: squash(css.slice(block.start, i)), parents: stack.map(s => s.selector) });
      last = i + 1;
    }
  }
  return found;
}

const animated = ['prompt-text', 'agent-card', 'card-row', 'btn-shove', 'chat-bubble', 'bubble', 'spend-fill', 'approve-stamp', 'knowledge-row', 'panel-swap', 'sticky-cta'];

describe('site.css', () => {
  const site = blocks(read('site.css'));

  it('turns the shared shadow tokens brutal through the theme', () => {
    const theme = site.find(b => b.selector === '@theme' && b.body.includes('--shadow-card'))!;
    expect(theme.body).toMatch(/--shadow-card: 4px 4px 0 var\(--brutal-shadow\)/);
    expect(theme.body).toMatch(/--shadow-pop: 6px 6px 0 var\(--brutal-shadow\)/);
  });

  it('borders shared cards and rings the nav button outside any layer', () => {
    const border = site.find(b => /^:is\(\.shadow-card, ?\.shadow-pop\)$/.test(b.selector))!;
    expect(border.parents).toEqual([]);
    expect(border.body).toContain('border: 2px solid var(--brutal-line)');
    const ring = site.find(b => b.selector === '.btn-brutal:focus-visible')!;
    expect(ring.parents).toEqual([]);
    expect(ring.body).toContain('outline-color: var(--brutal-line)');
  });

  it('keeps focused elements clear of the mobile sticky bar', () => {
    const rule = site.find(b => b.selector === 'html' && b.parents.some(p => /@media \(width < 40rem\)/.test(p)))!;
    expect(rule.body).toContain('scroll-padding-bottom: 5rem');
  });
});

describe('main.css', () => {
  it('imports site.css after the shared layer', () => {
    const imports = [...read('main.css').matchAll(/@import ["']([^"']+)["']/g)].map(m => m[1]);
    expect(imports.indexOf('./site.css')).toBeGreaterThan(imports.indexOf('../shared/shared.css'));
    expect(imports.indexOf('../shared/shared.css')).toBeGreaterThan(-1);
    expect(imports.indexOf('./agent-motion.css')).toBeGreaterThan(imports.indexOf('./site.css'));
  });
});

describe('agent-motion.css', () => {
  const source = read('agent-motion.css');
  const motion = blocks(source);

  it('types the prompt in a fixed 1800ms for any length', () => {
    const typing = motion.find(b => b.selector === '.is-typing .prompt-text' && b.parents.length === 0)!;
    expect(typing.body).toMatch(/animation: prompt-type 1800ms steps\(var\(--n\), end\) 200ms both/);
    expect(source).not.toContain('calc(var(--n)');
  });

  it('truncates and fades the prompt below 40rem', () => {
    const narrow = motion.filter(b => b.parents.some(p => /@media \(width < 40rem\)|@media \(max-width: 40rem\)/.test(p)));
    const text = narrow.find(b => b.selector === '.prompt-text')!;
    expect(text.body).not.toContain('white-space');
    expect(text.body).toContain('width: auto');
    expect(text.body).toContain('clip-path: none');
    const typing = narrow.find(b => b.selector === '.is-typing .prompt-text')!;
    expect(typing.body).toMatch(/animation: fade-in 300ms 200ms both/);
    expect(typing.body).toContain('width: auto');
    expect(typing.body).toContain('display: block');
  });

  it('pauses every animated class off screen', () => {
    const paused = motion.filter(b => b.selector.includes('[data-inview="false"]') && b.body.includes('animation-play-state: paused'));
    for (const name of animated) {
      expect(paused.some(b => b.selector.includes(`.${name}`)), name).toBe(true);
    }
  });

  it('has the reduced-motion forms for the motion toggle and the OS setting', () => {
    const toggle = motion.filter(b => b.selector.includes(':root[data-motion="reduce"]') && b.parents.length === 0);
    const os = motion.filter(b => b.parents.some(p => p.includes('prefers-reduced-motion: reduce')) && b.selector.includes(':root:not([data-motion="full"])'));
    for (const name of ['prompt-text', 'agent-card', 'chat-bubble', 'spend-fill', 'knowledge-row', 'panel-swap', 'sticky-cta']) {
      expect(toggle.some(b => b.selector.includes(`.${name}`)), `toggle ${name}`).toBe(true);
      expect(os.some(b => b.selector.includes(`.${name}`)), `os ${name}`).toBe(true);
    }
  });

  it('gives inactive channel tabs the body color at opacity 0.8', () => {
    const inactive = motion.find(b => b.selector === '.channel-tab:not(.tab-active)')!;
    expect(inactive.body).toContain('color: var(--color-base-content)');
    expect(inactive.body).toMatch(/opacity: 0?\.8/);
  });

  it('eases entrances with an overshoot and slides the tab panel in', () => {
    expect(source).toMatch(/\.card-row\.is-shown \{\s*animation: chip-pop 260ms cubic-bezier\(0\.34, 1\.56, 0\.64, 1\) calc\(var\(--i\) \* 160ms\) both/);
    const swap = motion.find(b => b.selector === '.panel-swap' && b.parents.length === 0)!;
    expect(swap.body).toMatch(/animation: panel-in 280ms cubic-bezier\(0\.34, 1\.56, 0\.64, 1\) both/);
  });

  it('keeps inactive channel tabs at opacity 0.8 or more', () => {
    const tab = motion.find(b => b.selector === '.channel-tab')!;
    const opacity = Number(tab.body.match(/opacity: ([\d.]+)/)![1]);
    expect(opacity).toBeGreaterThanOrEqual(0.8);
  });
});
