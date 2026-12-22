// @vitest-environment happy-dom
import { readFileSync } from 'node:fs';
import { mount } from '@vue/test-utils';
import { describe, expect, it } from 'vitest';
import en from '~~/i18n/locales/en-US.json';
import id from '~~/i18n/locales/id-ID.json';
import OpenwaDevicePicker from './OpenwaDevicePicker.vue';

const labels = { hint: 'HINT', org: 'Org', project: 'Project', device: 'Device', notManager: 'NM', empty: 'Empty', bind: 'Bind', loading: 'Loading' };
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

describe('copy', () => {
  it('has the new keys in both locales', () => {
    for (const k of ['openwa.pick_hint', 'openwa.pick_not_manager', 'openwa.signin_needed', 'openwa.reconnect', 'openwa.method_key_hint'] as const) {
      expect((en as Record<string, string>)[k], k).toBeTruthy();
      expect((id as Record<string, string>)[k], k).toBeTruthy();
    }
    const e = en as Record<string, string>;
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
