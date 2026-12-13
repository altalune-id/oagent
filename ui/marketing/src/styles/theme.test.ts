import { readFileSync } from 'node:fs';
import { resolve } from 'node:path';
import { describe, expect, it } from 'vite-plus/test';

const css = readFileSync(resolve(import.meta.dirname, 'main.css'), 'utf8');

function theme(name: string): Record<string, string> {
  const block = css.match(new RegExp(`name:\\s*["']${name}["'];([\\s\\S]*?)\\n\\}`))![1]!;
  return Object.fromEntries([...block.matchAll(/(--[\w-]+):([^;]+);/g)].map(m => [m[1]!, m[2]!.trim()]));
}

function srgb(color: string): [number, number, number] {
  const [, l, pct, c, h] = color.match(/oklch\(([\d.]+)(%?)\s+([\d.]+)\s+([\d.]+)\)/)!;
  const L = Number(l) / (pct ? 100 : 1);
  const a = Number(c) * Math.cos((Number(h) * Math.PI) / 180);
  const b = Number(c) * Math.sin((Number(h) * Math.PI) / 180);
  const l3 = (L + 0.3963377774 * a + 0.2158037573 * b) ** 3;
  const m3 = (L - 0.1055613458 * a - 0.0638541728 * b) ** 3;
  const s3 = (L - 0.0894841775 * a - 1.291485548 * b) ** 3;
  const linear = [
    4.0767416621 * l3 - 3.3077115913 * m3 + 0.2309699292 * s3,
    -1.2684380046 * l3 + 2.6097574011 * m3 - 0.3413193965 * s3,
    -0.0041960863 * l3 - 0.7034186147 * m3 + 1.707614701 * s3,
  ].map(v => Math.min(1, Math.max(0, v)));
  return linear.map(v => (v <= 0.0031308 ? 12.92 * v : 1.055 * v ** (1 / 2.4) - 0.055)) as [number, number, number];
}

function blendLuminance(fg: string, bg: string, alpha: number): number {
  const lin = (v: number) => (v <= 0.04045 ? v / 12.92 : ((v + 0.055) / 1.055) ** 2.4);
  const [f, b] = [srgb(fg), srgb(bg)];
  const [r, g, bl] = f.map((v, i) => lin(alpha * v + (1 - alpha) * b[i]!)) as [number, number, number];
  return 0.2126 * r + 0.7152 * g + 0.0722 * bl;
}

function luminance(color: string): number {
  const [, l, pct, c, h] = color.match(/oklch\(([\d.]+)(%?)\s+([\d.]+)\s+([\d.]+)\)/)!;
  const L = Number(l) / (pct ? 100 : 1);
  const a = Number(c) * Math.cos((Number(h) * Math.PI) / 180);
  const b = Number(c) * Math.sin((Number(h) * Math.PI) / 180);
  const l3 = (L + 0.3963377774 * a + 0.2158037573 * b) ** 3;
  const m3 = (L - 0.1055613458 * a - 0.0638541728 * b) ** 3;
  const s3 = (L - 0.0894841775 * a - 1.291485548 * b) ** 3;
  const clamp = (v: number) => Math.min(1, Math.max(0, v));
  const r = clamp(4.0767416621 * l3 - 3.3077115913 * m3 + 0.2309699292 * s3);
  const g = clamp(-1.2684380046 * l3 + 2.6097574011 * m3 - 0.3413193965 * s3);
  const bl = clamp(-0.0041960863 * l3 - 0.7034186147 * m3 + 1.707614701 * s3);
  return 0.2126 * r + 0.7152 * g + 0.0722 * bl;
}

function contrast(a: string, b: string): number {
  const [x, y] = [luminance(a), luminance(b)].sort((p, q) => q - p) as [number, number];
  return (x + 0.05) / (y + 0.05);
}

const text: [string, string][] = [
  ['--color-base-content', '--color-base-100'],
  ['--color-base-content', '--color-base-200'],
  ['--hero-fg', '--hero-bg'],
  ['--color-primary-content', '--color-primary'],
  ['--color-accent-content', '--color-accent'],
  ['--color-accent', '--color-base-100'],
  ['--color-neutral-content', '--color-neutral'],
  ['--color-primary', '--color-neutral'],
  ['--color-info', '--color-base-100'],
  ['--color-success', '--color-base-100'],
  ['--color-error', '--color-base-100'],
  ['--color-success-content', '--color-success'],
  ['--color-warning-content', '--color-warning'],
];

const lines: [string, string][] = [
  ['--brutal-line', '--color-base-100'],
  ['--brutal-shadow', '--color-base-100'],
];

describe.each(['site-light', 'site-dark'])('%s theme', (name) => {
  const t = theme(name);

  it.each(text)('keeps %s on %s at 4.5:1 or more', (fg, bg) => {
    expect(contrast(t[fg]!, t[bg]!)).toBeGreaterThanOrEqual(4.5);
  });

  it.each(['--color-base-100', '--color-base-200'])('keeps inactive tab labels at 0.8 opacity readable on %s', (bg) => {
    const fg = blendLuminance(t['--color-base-content']!, t[bg]!, 0.8);
    const back = luminance(t[bg]!);
    const [x, y] = [fg, back].sort((p, q) => q - p) as [number, number];
    expect((x + 0.05) / (y + 0.05)).toBeGreaterThanOrEqual(4.5);
  });

  it.each(lines)('keeps %s on %s at 3:1 or more', (fg, bg) => {
    expect(contrast(t[fg]!, t[bg]!)).toBeGreaterThanOrEqual(3);
  });
});
