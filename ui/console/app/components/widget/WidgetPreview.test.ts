// @vitest-environment happy-dom
import { create, fromJson } from '@bufbuild/protobuf';
import { flushPromises, mount } from '@vue/test-utils';
import { createPinia, setActivePinia } from 'pinia';
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest';
import { WidgetConfigSchema, WidgetSchema, WidgetServerSchema } from '#gen/widget/v1/widget_pb';
import { setClient } from '#test/nuxt-globals';
import { useAuthStore } from '~/stores/auth';
import { useWidgetsStore } from '~/stores/widgets';
import { formFrom } from './widgetForm';
import WidgetPreview from './WidgetPreview.vue';

interface Options { widget: string; baseUrl: string; getToken?: () => Promise<string>; fetch: typeof fetch; storage: Storage; open: boolean; scheme: string; locale: string; target?: Element; }

const createPreviewSession = vi.fn();
const handle = { destroy: vi.fn(), setConfig: vi.fn() };
const init = vi.fn((_: Options) => handle);
const config = fromJson(WidgetConfigSchema, { layout: 'WIDGET_LAYOUT_BUBBLE', theme: { light: { accent: '#111111', surface: '#ffffff', text: '#111111' }, dark: { accent: '#eeeeee', surface: '#111111', text: '#eeeeee' } } });
const widget = create(WidgetSchema, { id: 'wgtwgtwgtwgtwgtwgtwg2', config, effectiveConfig: config });

// frameDocument takes the bundle tag as inert text, which keeps it in the page and stops happy-dom fetching it.
function frameDocument() {
  const doc = document.implementation.createHTMLDocument();
  const append = doc.head.append.bind(doc.head);
  const appended = vi.spyOn(doc.head, 'append').mockImplementation((...nodes) => {
    (nodes[0] as HTMLScriptElement).type = 'text/plain';
    append(...nodes);
  });
  return { doc, appended };
}

async function preview(props: { published?: boolean } = {}) {
  const { doc, appended } = frameDocument();
  const current = vi.spyOn(HTMLIFrameElement.prototype, 'contentDocument', 'get').mockReturnValue(doc);
  vi.spyOn(HTMLIFrameElement.prototype, 'contentWindow', 'get').mockReturnValue({ oagentWidget: { init }, fetch: vi.fn() } as never);
  // NOTE: a frame with no src fires load while it is inserted, before the component has its ref.
  const insert = Node.prototype.insertBefore;
  vi.spyOn(Node.prototype, 'insertBefore').mockImplementation(function <T extends Node>(this: Node, child: T, ref: Node | null) {
    const added = insert.call(this, child, ref) as T;
    if (child instanceof HTMLIFrameElement) {
      child.dispatchEvent(new Event('load'));
    }
    return added;
  });
  const w = mount(WidgetPreview, { props: { form: formFrom(widget), published: true, ...props } });
  const script = appended.mock.calls[0]![0] as HTMLScriptElement;
  script.dispatchEvent(new Event('load'));
  await vi.advanceTimersByTimeAsync(400);
  await flushPromises();
  return { w, doc, script, appended, current, options: () => init.mock.calls.at(-1)![0] };
}

beforeEach(() => {
  setActivePinia(createPinia());
  vi.useFakeTimers();
  init.mockClear();
  handle.destroy.mockClear();
  handle.setConfig.mockClear();
  createPreviewSession.mockReset().mockResolvedValue({ token: 'wst_secret', expiresIn: 900 });
  setClient('$widgetClient', { createPreviewSession });
  useWidgetsStore().widget = widget;
});

afterEach(() => {
  vi.useRealTimers();
  vi.restoreAllMocks();
});

describe('widget preview', () => {
  it('runs the real bundle from this console and signs in as the member', async () => {
    const { script, options } = await preview();
    expect(script.getAttribute('src')).toBe(`${window.location.origin}/widget/v1/inline.js`);
    expect(options()).toMatchObject({ widget: widget.id, baseUrl: window.location.origin, open: true, locale: 'en-US' });
    expect(await options().getToken!()).toBe('wst_secret');
    expect(createPreviewSession).toHaveBeenCalledWith({ id: widget.id });
    const answered = await (await options().fetch(`${window.location.origin}/api/v1/widget/${widget.id}/config`)).json();
    expect(answered).toMatchObject({ enabled: true, signed: true, anonymous: false, config: { layout: 'bubble' } });
    expect(JSON.stringify({ ...localStorage })).not.toContain('wst_');
  });

  it('boots once where the frame loads as it is inserted', async () => {
    const { appended } = await preview();
    expect(appended).toHaveBeenCalledOnce();
    expect(init).toHaveBeenCalledOnce();
  });

  it('does nothing on a later load of the same document', async () => {
    const { w, appended } = await preview();
    await w.get('iframe').trigger('load');
    await vi.advanceTimersByTimeAsync(400);
    expect(appended).toHaveBeenCalledOnce();
    expect(init).toHaveBeenCalledOnce();
    expect(handle.destroy).not.toHaveBeenCalled();
  });

  it('boots again in a document that replaced the first, and ends the old instance', async () => {
    const { w, current } = await preview();
    const next = frameDocument();
    current.mockReturnValue(next.doc);
    await w.get('iframe').trigger('load');
    expect(handle.destroy).toHaveBeenCalledOnce();
    (next.appended.mock.calls[0]![0] as HTMLScriptElement).dispatchEvent(new Event('load'));
    await vi.advanceTimersByTimeAsync(400);
    expect(init).toHaveBeenCalledTimes(2);
  });

  it('keeps the last valid look while a value is refused, and says which', async () => {
    const { w, options } = await preview();
    const next = formFrom(widget);
    next.light.accent = 'red';
    await w.setProps({ form: next });
    await vi.advanceTimersByTimeAsync(400);
    expect(init).toHaveBeenCalledTimes(1);
    expect(w.text()).toContain('widget.preview_invalid');
    expect((await (await options().fetch(`${window.location.origin}/api/v1/widget/${widget.id}/config`)).json()).config.theme.light.accent).toBe('#111111');
  });

  it('starts over with a changed look, and switches light, dark and language in place', async () => {
    const { w, options } = await preview();
    const next = formFrom(widget);
    next.launcherText = 'Ask us';
    await w.setProps({ form: next });
    await vi.advanceTimersByTimeAsync(400);
    expect(handle.destroy).toHaveBeenCalledTimes(1);
    expect(init).toHaveBeenCalledTimes(2);
    expect(init.mock.calls[1]![0].storage).toBe(init.mock.calls[0]![0].storage);
    await w.get('input[value="dark"]').setValue(true);
    await w.get('select').setValue('id-ID');
    expect(handle.setConfig).toHaveBeenLastCalledWith({ scheme: 'dark', locale: 'id-ID' });
    expect(init).toHaveBeenCalledTimes(2);
    expect(options().open).toBe(true);
  });

  it('gives a page element to the container layout', async () => {
    const next = formFrom(widget);
    next.layout = 2 + 1;
    const { w, doc, options } = await preview();
    await w.setProps({ form: next });
    await vi.advanceTimersByTimeAsync(400);
    expect(options().target).toBe(doc.querySelector('[data-preview-target]'));
  });

  it('sizes the frame as a phone or a desktop', async () => {
    const { w } = await preview();
    expect(w.get('iframe').classes()).toContain('max-w-[390px]');
    await w.get('input[value="desktop"]').setValue(true);
    expect(w.get('iframe').classes()).toContain('min-w-[640px]');
  });

  it('shows the look without a session, and takes no input, for someone who may not run agents', async () => {
    useAuthStore().me = { permissions: ['widget:read'] } as never;
    const { w, options } = await preview();
    expect(options().getToken).toBeUndefined();
    expect(createPreviewSession).not.toHaveBeenCalled();
    expect(w.get('iframe').attributes('inert')).toBeDefined();
    expect(w.text()).toContain('widget.preview_no_run');
    const answered = await (await options().fetch(`${window.location.origin}/api/v1/widget/${widget.id}/config`)).json();
    expect(answered).toMatchObject({ anonymous: true, signed: false });
  });

  it('turns sending off and says why when nothing is published', async () => {
    const { w, options } = await preview({ published: false });
    expect(options().getToken).toBeUndefined();
    expect(createPreviewSession).not.toHaveBeenCalled();
    expect(w.text()).toContain('widget.preview_not_published');
  });

  it('turns sending off and says why when the server cannot sign sessions', async () => {
    useWidgetsStore().server = create(WidgetServerSchema, { baseUrl: 'https://oagent.example.test', canSwitchOn: false });
    const { w, options } = await preview();
    expect(options().getToken).toBeUndefined();
    expect(createPreviewSession).not.toHaveBeenCalled();
    expect(w.text()).toContain('widget.cannot_switch_on_why');
  });

  it('ends the chat with the page', async () => {
    const { w } = await preview();
    w.unmount();
    expect(handle.destroy).toHaveBeenCalledTimes(1);
  });
});
