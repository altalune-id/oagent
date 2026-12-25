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
