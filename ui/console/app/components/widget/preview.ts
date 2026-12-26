import type { WidgetForm } from './widgetForm';
import { create } from '@bufbuild/protobuf';
import { checkRequest } from '#base/lib/validation/violations';
import { WidgetConfigSchema, WidgetFont, WidgetLayout, WidgetSide } from '#gen/widget/v1/widget_pb';
import { toConfig } from './widgetForm';

const layouts: Record<number, string> = { [WidgetLayout.BUBBLE]: 'bubble', [WidgetLayout.PANEL]: 'panel', [WidgetLayout.CONTAINER]: 'container', [WidgetLayout.PAGE]: 'page' };
const sides: Record<number, string> = { [WidgetSide.LEFT]: 'left', [WidgetSide.RIGHT]: 'right' };
const fonts: Record<number, string> = { [WidgetFont.SITE]: 'site', [WidgetFont.SYSTEM]: 'system' };

// NOTE: the server's public config leaves unset fields out.
function present<T extends object>(o: T): Partial<T> {
  return Object.fromEntries(Object.entries(o).filter(([, v]) => v !== undefined && v !== '' && !(Array.isArray(v) && v.length === 0))) as Partial<T>;
}

// previewConfig is the config the server's public route would answer once the form is saved.
export function previewConfig(form: WidgetForm) {
  const config = toConfig(form);
  const texts = Object.fromEntries(Object.entries(config.texts ?? {}).map(([locale, t]) => [locale, present(t!)]));
  return present({
    layout: layouts[form.layout],
    side: sides[form.side],
    launcher_text: form.launcherText,
    edge_offset: form.stored?.edgeOffset ?? form.effective?.edgeOffset,
    theme: present({ light: present(form.light), dark: present(form.dark), radius: form.radius, font: fonts[form.font] }),
    texts: Object.keys(texts).length > 0 ? texts : undefined,
    privacy_url: config.privacyUrl,
    contact_url: config.contactUrl,
    sign_in_url: config.signInUrl,
    logo_url: config.logoUrl,
  });
}

const hexColor = /^#[\da-f]{6}$/i;
const unsafeInLink = /[^\x21-\x7E]|["'<>\\()]/;
const atom = '[\\w!#$&*+/=?^`{|}~-]+';
const address = new RegExp(`^(?!.*[%#?])${atom}(?:\\.${atom})*@${atom}(?:\\.${atom})*$`);
// NOTE: the server takes only a host and port a browser leaves as written.
const authority = /^(?:\[(?!::ffff:)[\da-f:]+\]|[\da-z_-]+(?:\.[\da-z_-]+)*)(?::[1-9]\d*)?$/;

function linkAllowed(raw: string, mailto: boolean): boolean {
  if (unsafeInLink.test(raw)) {
    return false;
  }
  if (raw.startsWith('mailto:')) {
    return mailto && address.test(raw.slice('mailto:'.length));
  }
  const written = /^https:\/\/([^#/?]*)/.exec(raw)?.[1];
  return !!written && authority.test(written) && URL.canParse(raw) && new URL(raw).host === written;
}

// previewProblems names the fields a save would refuse: the proto rules, the colors and the link rules.
export function previewProblems(form: WidgetForm): string[] {
  const config = toConfig(form);
  const found = new Set(Object.keys(checkRequest(WidgetConfigSchema, create(WidgetConfigSchema, config))).map(field => field.split(/[.[]/)[0]!));
  if (found.has('theme') || [...Object.values(form.light), ...Object.values(form.dark)].some(color => !hexColor.test(color))) {
    found.delete('theme');
    found.add('color');
  }
  const links = [['privacy_url', config.privacyUrl, false], ['contact_url', config.contactUrl, true], ['sign_in_url', config.signInUrl, false], ['logo_url', config.logoUrl, false]] as const;
  for (const [field, value, mailto] of links) {
    if (value && !linkAllowed(value, mailto)) {
      found.add(field);
    }
  }
  return [...found];
}

// SECURITY: answers one request, the widget's own config; every other one goes on as it is.
export function previewFetch(base: string, widget: string, config: () => object, real: typeof fetch): typeof fetch {
  const own = `${base}/api/v1/widget/${encodeURIComponent(widget)}/config`;
  return async (input, init) => (input === own && (init?.method ?? 'GET') === 'GET' ? Response.json(config()) : real(input, init));
}

// SECURITY: the preview's chat ids live and die with the page, never in the console's localStorage.
export function memoryStorage(): Storage {
  const items = new Map<string, string>();
  return {
    get length() {
      return items.size;
    },
    key: index => [...items.keys()][index] ?? null,
    getItem: key => items.get(key) ?? null,
    setItem: (key, value) => void items.set(key, String(value)),
    removeItem: key => void items.delete(key),
    clear: () => items.clear(),
  };
}

// desktopFrame is the frame of a desktop page in a stage of that size: never narrower than 1024 px, shrunk to fit.
export function desktopFrame(stage: { width: number, height: number }) {
  const width = Math.max(1024, stage.width);
  const scale = stage.width / width;
  const height = Math.min(stage.height / scale, Math.max(stage.height, 800));
  return { width: `${width}px`, height: `${height}px`, transform: `scale(${scale})`, top: `${(stage.height - height * scale) / 2}px` };
}

// phoneFrame is the frame of a phone in a stage of that size, at true size.
export function phoneFrame(stage: { width: number, height: number }) {
  return { width: `${Math.min(390, stage.width)}px`, height: `${Math.min(844, stage.height)}px` };
}

const gutter = 'clamp(16px, 6vw, 64px)';

// previewSite draws a plain page for the chat to sit on; beside leaves room for a chat in the page.
export function previewSite(doc: Document, dark: boolean, beside: boolean): HTMLElement {
  const box = (css: string, ...children: HTMLElement[]) => {
    const el = doc.createElement('div');
    el.style.cssText = css;
    el.append(...children);
    return el;
  };
  const bar = (width: string, height: number, css = '') => box(`width: ${width}; height: ${height}px; border-radius: 6px; background: ${dark ? '#33383a' : '#d9dcde'}; ${css}`);
  const site = box(
    `position: absolute; inset: 0; overflow: hidden; box-sizing: border-box; padding: 24px ${gutter}; background: ${dark ? '#1d2022' : '#f4f5f6'}`,
    box(`display: flex; gap: 16px; align-items: center; margin-bottom: ${beside ? 28 : 48}px`, bar('96px', 20, 'margin-inline-end: auto'), bar('56px', 10), bar('56px', 10), bar('56px', 10)),
    box(
      `overflow: hidden; ${beside ? 'width: max(0px, 100% - 520px)' : ''}`,
      bar('min(420px, 90%)', 32, 'margin-bottom: 16px'),
      bar('min(340px, 80%)', 12, 'margin-bottom: 10px'),
      bar('min(300px, 70%)', 12, 'margin-bottom: 40px'),
      box(`display: grid; gap: 20px; grid-template-columns: repeat(${beside ? 2 : 3}, 1fr); margin-bottom: 32px`, ...Array.from({ length: beside ? 2 : 3 }, () => bar('100%', 190))),
      bar('60%', 12, 'margin-bottom: 10px'),
      bar('52%', 12),
    ),
  );
  site.dataset.previewSite = '';
  site.setAttribute('aria-hidden', 'true');
  return site;
}

// previewTarget is the page element a container chat lives in.
export function previewTarget(doc: Document): HTMLElement {
  const target = doc.createElement('div');
  target.dataset.previewTarget = '';
  target.style.cssText = `position: absolute; top: 60px; right: ${gutter}; bottom: clamp(0px, 6vw - 23px, 24px); width: min(480px, 100% - 2 * ${gutter})`;
  return target;
}
