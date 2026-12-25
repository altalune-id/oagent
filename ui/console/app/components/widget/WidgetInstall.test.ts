// @vitest-environment happy-dom
import { create } from '@bufbuild/protobuf';
import { mount } from '@vue/test-utils';
import { createPinia, setActivePinia } from 'pinia';
import { beforeEach, describe, expect, it } from 'vitest';
import { WidgetLayout, WidgetSchema, WidgetServerSchema } from '#gen/widget/v1/widget_pb';
import { useWidgetsStore } from '~/stores/widgets';
import WidgetInstall from './WidgetInstall.vue';

const server = { canSwitchOn: true, baseUrl: 'https://chat.example.com', pageEmbed: true, directLink: true };

function install(widget: object = {}, over: object = {}, canEdit = true) {
  const store = useWidgetsStore();
  store.widget = create(WidgetSchema, { id: 'wgtwgtwgtwgtwgtwgtwg2', enabled: true, allowAnonymous: true, effectiveConfig: { layout: WidgetLayout.BUBBLE }, ...widget });
  store.server = create(WidgetServerSchema, { ...server, ...over });
  const w = mount(WidgetInstall, { props: { canEdit, directLink: false } });
  const pick = (form: string) => w.get(`input[value="${form}"]`).setValue(true);
  const has = (id: string) => w.find(`[data-testid="snippet-${id}"]`).exists();
  return { w, pick, has };
}

beforeEach(() => setActivePinia(createPinia()));

describe('widget install tab', () => {
  it('shows the anonymous script, and no server example without signed users', () => {
    const { w, has } = install();
    expect([has('anonymous'), has('signed'), has('mint')]).toEqual([true, false, false]);
    expect(w.text()).toContain('https://chat.example.com/widget/v1/loader.js');
    expect(w.text()).not.toContain('widget.install_old_safari');
  });

  it('adds the signed snippet and the server example, minting on the API address', () => {
    const { w, has } = install({ allowSigned: true });
    expect([has('anonymous'), has('signed'), has('mint')]).toEqual([true, true, true]);
    expect(w.text()).toContain(`${window.location.origin}/api/v1/widget-tokens`);
  });

  it('offers no anonymous snippet when anonymous visitors are off', async () => {
    const { w, pick, has } = install({ allowAnonymous: false, allowSigned: true });
    expect([has('anonymous'), has('signed')]).toEqual([false, true]);
    await pick('page');
    expect(w.text()).toContain('widget.install_anonymous_off');
    expect(has('signed')).toBe(false);
  });

  it('says a page iframe serves anonymous visitors only, and that old Safari cannot use it', async () => {
    const { w, pick } = install({ allowSigned: true });
    await pick('page');
    expect(w.text()).toContain('widget.install_anonymous_only');
    expect(w.text()).toContain('widget.install_old_safari');
  });

  it('turns the direct link on from here, and shows the address only once that is saved', async () => {
    const { w, pick, has } = install();
    await pick('link');
    expect(has('anonymous')).toBe(false);
    expect(w.text()).toContain('widget.install_link_off');
    await w.get('[data-testid="direct-link"]').setValue(true);
    expect(w.emitted('update:directLink')).toEqual([[true]]);
    useWidgetsStore().widget!.directLink = true;
    await w.vm.$nextTick();
    expect(has('anonymous')).toBe(true);
    expect(w.text()).toContain('widget.install_link_open');
  });

  it('says why a form is not available on this server', async () => {
    const { w, pick, has } = install({ enabled: false }, { pageEmbed: false, directLink: false });
    expect(w.text()).toContain('widget.install_off');
    for (const form of ['frame', 'page']) {
      await pick(form);
      expect(w.text()).toContain('widget.install_no_frame');
      expect(has('anonymous')).toBe(false);
    }
    await pick('link');
    expect(w.text()).toContain('widget.install_no_link');
  });

  it('names, in the policy help, the scripts host for scripts and the server for the rest', async () => {
    const { w, pick } = install({}, { scriptUrl: 'https://scripts.example.com/oagent/widget/v1/loader.js' });
    const policy = () => w.findAll('details dt').map(dt => [dt.text(), dt.element.nextElementSibling!.textContent!.trim()]);
    expect(policy()).toEqual([['script-src', 'https://scripts.example.com'], ['connect-src', server.baseUrl]]);
    await pick('frame');
    expect(policy()).toEqual([['script-src', 'https://scripts.example.com'], ['frame-src', server.baseUrl]]);
    await pick('page');
    expect(policy()).toEqual([['frame-src', server.baseUrl]]);
  });

  it('names the server for every directive without a scripts address', () => {
    const { w } = install();
    expect(w.findAll('details dd').map(dd => dd.text())).toEqual([server.baseUrl, server.baseUrl]);
  });

  it('offers nothing on a server with no public address', () => {
    const { w, has } = install({}, { baseUrl: '' });
    expect(w.text()).toContain('widget.install_no_address');
    expect(has('anonymous')).toBe(false);
  });
});
