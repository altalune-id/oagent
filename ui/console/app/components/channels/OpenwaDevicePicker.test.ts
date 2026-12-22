import { readFileSync } from 'node:fs';
// @vitest-environment happy-dom
import { join } from 'node:path';
import { mount } from '@vue/test-utils';
import { describe, expect, it } from 'vitest';
import en from '~~/i18n/locales/en-US.json';
import id from '~~/i18n/locales/id-ID.json';
import OpenwaDevicePicker from './OpenwaDevicePicker.vue';

const labels = { hint: 'HINT', org: 'Org', project: 'Project', device: 'Device', notManager: 'NM', empty: 'Empty', bind: 'Bind', loading: 'Loading', chooseOrg: 'Pick org', chooseProject: 'Pick project', chooseDevice: 'Pick device' };
const props = { orgs: [], projects: [], devices: [], labels, org: 'o', project: 'p' };

function options(devices: { id: string, name: string, phone: string, state: string }[]) {
  const w = mount(OpenwaDevicePicker, { props: { ...props, devices } });
  return w.findAll('select')[2]!.findAll('option').slice(1).map(o => o.text());
}

describe('openwaDevicePicker', () => {
  it('shows the hint at the top', () => {
    const w = mount(OpenwaDevicePicker, { props });
    expect(w.text().startsWith('HINT')).toBe(true);
  });

  it('joins device name and phone with a middle dot and skips an empty part', () => {
    expect(options([
      { id: 'a', name: 'Phone Budi', phone: '+628111', state: 'ready' },
      { id: 'b', name: 'Phone Sari', phone: '', state: 'ready' },
      { id: 'c', name: '', phone: '+628333', state: 'ready' },
    ])).toEqual(['Phone Budi · +628111', 'Phone Sari', '+628333']);
  });
});

describe('states and look', () => {
  const orgs = [{ id: 'o', slug: 's', name: 'N', manager: false }];
  const devs = [{ id: 'a', name: 'A', phone: '', state: 'ready' }];

  it('wraps long names in the warning alert', () => {
    const w = mount(OpenwaDevicePicker, { props: { ...props, orgs } });
    const alert = w.get('[role="alert"]');
    expect(alert.classes()).toContain('wrap-anywhere');
    expect(alert.classes()).not.toContain('break-words');
    expect(alert.classes()).toContain('alert-soft');
  });

  it('disables selects by state and keeps Bind independent of manager', () => {
    const idle = mount(OpenwaDevicePicker, { props: { ...props, orgs, org: '', project: '' } }).findAll('select');
    expect(idle.map(s => s.attributes('disabled') !== undefined)).toEqual([false, true, true]);
    const loading = mount(OpenwaDevicePicker, { props: { ...props, orgs, org: 'o', project: 'p', loading: true, devices: devs } }).findAll('select');
    expect(loading.map(s => s.attributes('disabled') !== undefined)).toEqual([true, true, false]);
    const none = mount(OpenwaDevicePicker, { props: { ...props, orgs: [{ ...orgs[0]!, manager: true }], org: 'o', project: 'p' } }).findAll('select');
    expect(none.map(s => s.attributes('disabled') !== undefined)).toEqual([false, false, true]);
    const nm = mount(OpenwaDevicePicker, { props: { ...props, orgs, devices: devs, device: 'a' } });
    expect(nm.findAll('select')[1]!.attributes('disabled')).toBeDefined();
    expect(nm.get('button').attributes('disabled')).toBeUndefined();
  });

  it('uses text-ui selects, sm button, placeholders and a plain no-devices line', () => {
    const w = mount(OpenwaDevicePicker, { props });
    for (const s of w.findAll('select')) {
      expect(s.classes()).toContain('text-ui');
    }
    expect(w.findAll('select').map(s => s.find('option').text())).toEqual(['Pick org', 'Pick project', 'Pick device']);
    expect(w.get('button').classes()).toContain('btn-sm');
    const p = w.find('p.text-base-content\\/70');
    expect(p.text()).toBe('Empty');
    expect(w.find('h3').exists()).toBe(false);
  });

  it('wraps the reconnect reason and connected-as line', () => {
    const src = readFileSync(join(process.cwd(), 'app/components/integration/IntegrationList.vue'), 'utf8');
    expect(src).not.toContain('break-words');
    expect(src.match(/wrap-anywhere/g)?.length).toBe(2);
  });
});

describe('copy', () => {
  it('has the new keys in both locales', () => {
    for (const k of ['openwa.pick_hint', 'openwa.pick_not_manager', 'openwa.signin_needed', 'openwa.reconnect', 'openwa.method_key_hint'] as const) {
      expect((en as Record<string, string>)[k], k).toBeTruthy();
      expect((id as Record<string, string>)[k], k).toBeTruthy();
    }
    const e = en as Record<string, string>;
    const d = id as Record<string, string>;
    expect(e['openwa.pick_org']).toBe('GOpenWA organization');
    expect(e['openwa.pick_project']).toBe('GOpenWA project');
    expect(e['openwa.pick_empty']).toBe('No devices in this project. Add one in GOpenWA, then come back.');
    expect(e['openwa.pick_choose_org']).toBe('Choose an organization');
    expect(e['openwa.pick_choose_project']).toBe('Choose a project');
    expect(e['openwa.pick_choose_device']).toBe('Choose a device');
    for (const k of ['openwa.pick_choose_org', 'openwa.pick_choose_project', 'openwa.pick_choose_device']) {
      expect(d[k], k).toBeTruthy();
    }
    const base = JSON.parse(readFileSync(join(process.cwd(), '../base/i18n/locales/en-US.json'), 'utf8')) as Record<string, string>;
    expect(base['apperror.CHN008']).toBe('Only an owner or admin of the GOpenWA organization can connect a number. Ask one to connect it.');
    expect(e['openwa.pick_not_manager']).toBe('Only an owner or admin of this GOpenWA organization can connect a number. Ask one to connect it, or pick another organization.');
    expect(e['openwa.pick_hint']).toBe('You\'re signed in to GOpenWA. Pick the number oagent should answer. Its messages will arrive in this agent.');
    expect(e['openwa.signin_needed']).toBe('Sign in to GOpenWA to finish connecting this number.');
    expect(e['openwa.reconnect']).toBe(e['integrations.reconnect']);
    expect(e['openwa.method_key_hint']).toMatch(/ Existing key connections keep working\.$/);
  });
});

describe('storybook imports', () => {
  it.each(['OpenwaDevicePicker.vue', 'OpenwaConnectModal.vue', 'useOpenwaPicker.ts', 'useOpenwaConnect.ts'])('%s imports every vue api it calls', (file) => {
    const src = readFileSync(new URL(file, import.meta.url), 'utf8');
    const imported = /import \{([^}]*)\} from 'vue'/.exec(src)?.[1] ?? '';
    for (const api of ['ref', 'computed', 'watch', 'reactive', 'toRef', 'shallowRef', 'useId', 'onScopeDispose']) {
      if (new RegExp(`\\b${api}\\(`).test(src)) {
        expect(imported, `${file} uses ${api}`).toMatch(new RegExp(`\\b${api}\\b`));
      }
    }
  });
});
