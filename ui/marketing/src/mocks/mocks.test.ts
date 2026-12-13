import type { VueWrapper } from '@vue/test-utils';
import { mount } from '@vue/test-utils';
import { describe, expect, it } from 'vite-plus/test';
import { en } from '../content/en';
import AgentBuildHero from './AgentBuildHero.vue';
import AgentCard from './AgentCard.vue';
import { apiJson } from './apiJson';
import ApprovalMock from './ApprovalMock.vue';
import ChannelPanel from './ChannelPanel.vue';
import ConsoleMock from './ConsoleMock.vue';
import KnowledgeMock from './KnowledgeMock.vue';
import { approvalCopyEn, heroCopyEn, knowledgeCopyEn, spendCopyEn } from './samples';
import SpendCapMeter from './SpendCapMeter.vue';

const channelProps: InstanceType<typeof ChannelPanel>['$props'] = {
  tabs: [
    { id: 'whatsapp', label: 'WhatsApp' },
    { id: 'app', label: 'Your app' },
    { id: 'try', label: 'Try it' },
  ],
  active: 'whatsapp',
  badges: { app: 'API', test: 'Test' },
  messages: { ask: heroCopyEn.ask, answer: heroCopyEn.answer },
  shown: { ask: true, answer: true },
  clearing: false,
  tabsLabel: heroCopyEn.tabsLabel,
};

const variants = ['conversations', 'memory', 'tools', 'model'] as const;

function pictures(): [VueWrapper, string][] {
  return [
    [mount(KnowledgeMock, { props: { copy: knowledgeCopyEn } }), knowledgeCopyEn.alt],
    [mount(ApprovalMock, { props: { copy: approvalCopyEn } }), approvalCopyEn.alt],
    [mount(SpendCapMeter, { props: { copy: spendCopyEn } }), spendCopyEn.alt],
  ];
}

describe('mocks', () => {
  it('hold no control inside any picture; the only controls are the three channel tabs', () => {
    const heroes: VueWrapper[] = [mount(AgentBuildHero, { props: { copy: heroCopyEn } }), mount(AgentBuildHero, { props: { copy: heroCopyEn, frame: 'empty' } })];
    const panel: VueWrapper = mount(ChannelPanel, { props: channelProps });
    const all: VueWrapper[] = [
      ...pictures().map(([w]) => w),
      ...heroes,
      panel,
      ...variants.map(variant => mount(ConsoleMock, { props: { variant, copy: en.mocks.console } })),
    ];
    for (const wrapper of all) {
      for (const picture of [wrapper, ...wrapper.findAll('[role="img"]')].filter(x => x.attributes('role') === 'img')) {
        expect(picture.find('button, a, [tabindex]').exists()).toBe(false);
      }
      const controls = wrapper.findAll('button, a, [tabindex]');
      if (wrapper === panel || heroes.includes(wrapper)) {
        expect(controls).toHaveLength(3);
        for (const control of controls) {
          expect(control.attributes('role')).toBe('tab');
          expect(control.element.closest('[role="img"]')).toBeNull();
        }
      } else {
        expect(controls).toHaveLength(0);
      }
    }
  });

  it('makes the hero a labeled group whose channel pane is a labeled picture in a tabpanel', () => {
    const w = mount(AgentBuildHero, { props: { copy: heroCopyEn } });
    expect(w.attributes('role')).toBe('group');
    expect(w.attributes('aria-label')).toBe(heroCopyEn.alt);
    const panel = w.find('[role="tabpanel"]');
    const picture = panel.find('[role="img"]');
    expect(picture.attributes('aria-label')).toBe(`${heroCopyEn.tabs.whatsapp}: ${heroCopyEn.ask} ${heroCopyEn.answer}`);
    for (const child of picture.element.children) {
      expect(child.getAttribute('aria-hidden')).toBe('true');
    }
    for (const picture of w.findAll('[role="img"]')) {
      expect(picture.attributes('aria-label')!.length).toBeGreaterThan(0);
    }
    for (const child of w.element.children) {
      expect(child.getAttribute('aria-hidden') === 'true' || child.querySelector('[role="tablist"]') !== null).toBe(true);
    }
  });

  it('label the pictures and hide their insides', () => {
    for (const [wrapper, alt] of pictures()) {
      expect(wrapper.attributes('role')).toBe('img');
      expect(alt.length).toBeGreaterThan(0);
      expect(wrapper.attributes('aria-label')).toBe(alt);
      for (const child of wrapper.element.children) {
        expect(child.getAttribute('aria-hidden')).toBe('true');
      }
    }
  });

  it('fills the console pictures with real content and marks them decorative', () => {
    const c = en.mocks.console;
    const expected = {
      conversations: [c.conversations.customer, c.conversations.step, c.conversations.agent, c.conversations.thanks],
      memory: [c.memory.person, ...c.memory.facts],
      tools: [...c.tools.items.map(i => i.name), c.tools.needsApproval],
      model: [...c.model.providers.map(p => p.model), c.model.keyValue, c.model.keySet],
    };
    for (const variant of variants) {
      const w = mount(ConsoleMock, { props: { variant, copy: c } });
      expect(w.attributes('aria-hidden')).toBe('true');
      expect(w.text()).toContain(c[variant].title);
      for (const text of expected[variant]) {
        expect(w.text(), `${variant}: ${text}`).toContain(text);
      }
    }
  });

  it('keeps every channel tab label on one line', () => {
    const w = mount(ChannelPanel, { props: channelProps });
    for (const tab of w.findAll('.channel-tab')) {
      expect(tab.classes()).toEqual(expect.arrayContaining(['whitespace-nowrap', 'flex-nowrap', 'text-sm', 'font-semibold', 'min-h-[35px]']));
      expect(tab.find('svg').classes()).toEqual(expect.arrayContaining(['shrink-0', 'sm:hidden']));
      expect(tab.find('span').classes()).toEqual(expect.arrayContaining(['sr-only', 'sm:not-sr-only', 'sm:whitespace-nowrap']));
    }
  });

  it('shows every tool name in full', () => {
    const w = mount(ConsoleMock, { props: { variant: 'tools', copy: en.mocks.console } });
    for (const name of w.findAll('[data-tool-name]')) {
      expect(name.classes()).not.toContain('truncate');
      expect(name.classes()).toContain('text-xs');
    }
    expect(w.findAll('[data-tool-name]')).toHaveLength(en.mocks.console.tools.items.length);
  });

  it('wraps long knowledge file names instead of cutting them', () => {
    const names = mount(KnowledgeMock, { props: { copy: knowledgeCopyEn } }).findAll('[data-source-name]');
    expect(names).toHaveLength(knowledgeCopyEn.sources.length);
    for (const name of names) {
      expect(name.classes()).not.toContain('truncate');
      expect(name.classes()).not.toContain('break-all');
      expect(name.classes()).toContain('break-words');
    }
  });

  it('turns Needs approval into an Approved stamp in place', () => {
    const base = { name: 'n', rows: heroCopyEn.agent, approvedLabel: heroCopyEn.approved, publishLabel: 'p', version: 'v1', liveLabel: heroCopyEn.live, shown: true, rowsShown: true, published: true, pressing: false };
    const pending = mount(AgentCard, { props: { ...base, approved: false, animate: true } });
    const row = (w: VueWrapper) => w.findAll('li').find(li => li.text().includes(heroCopyEn.agent.tool))!;
    expect(row(pending).findAll('.badge')).toHaveLength(1);
    expect(row(pending).text()).toContain(heroCopyEn.agent.needsApproval);
    const approved = mount(AgentCard, { props: { ...base, approved: true, animate: true } });
    const stamp = row(approved).find('[data-approved]');
    expect(row(approved).findAll('.badge')).toHaveLength(1);
    expect(stamp.text()).toBe(heroCopyEn.approved);
    expect(stamp.classes()).toEqual(expect.arrayContaining(['approve-stamp', 'is-shown']));
    expect(row(approved).text()).not.toContain(heroCopyEn.agent.needsApproval);
    const live = approved.find('[data-live]');
    expect(live.classes()).toEqual(expect.arrayContaining(['approve-stamp', 'is-shown']));
    expect(mount(AgentCard, { props: { ...base, approved: true, animate: false } }).find('[data-approved]').classes()).not.toContain('is-shown');
  });

  it('sizes each channel pane to a full exchange', () => {
    for (const active of ['whatsapp', 'app', 'try'] as const) {
      const w = mount(ChannelPanel, { props: { ...channelProps, active, apiPath: heroCopyEn.apiPath } });
      const pane = w.find('[data-pane]');
      expect(pane.classes()).not.toContain('min-h-48');
      expect(pane.classes()).not.toContain('flex-1');
      expect(pane.text()).toContain(heroCopyEn.ask);
      expect(pane.text()).toContain(heroCopyEn.answer);
    }
  });

  it('keeps provider names and model ids whole', () => {
    const w = mount(ConsoleMock, { props: { variant: 'model', copy: en.mocks.console } });
    for (const text of w.findAll('[data-provider] span')) {
      expect(text.classes()).toContain('whitespace-nowrap');
    }
    expect(w.findAll('[data-provider]')[0]!.classes()).toEqual(expect.arrayContaining(['flex-col', 'sm:flex-row']));
    const key = w.find('[data-key]');
    expect(key.classes()).not.toContain('truncate');
    expect(key.classes()).toContain('whitespace-nowrap');
    expect(key.text()).toBe('sk-ant-••••3fa9');
  });

  it('stamps the memory card once', () => {
    const w = mount(ConsoleMock, { props: { variant: 'memory', copy: en.mocks.console } });
    expect(w.findAll('[data-stamp]')).toHaveLength(1);
    expect(w.find('[data-stamp]').text()).toBe(en.mocks.console.memory.saved);
  });

  it('keeps the approval badge on the tool row', () => {
    const w = mount(ConsoleMock, { props: { variant: 'tools', copy: en.mocks.console } });
    const row = w.findAll('li').find(li => li.text().includes('refund_order'))!;
    expect(row.classes()).toEqual(expect.arrayContaining(['flex-wrap', 'gap-y-1']));
    expect(row.find('.badge-warning').classes()).toContain('whitespace-nowrap');
    expect(row.text()).toContain(en.mocks.console.tools.needsApproval);
  });

  it('shows the API call as readable JSON, with no protocol event names', () => {
    const w = mount(ChannelPanel, { props: { ...channelProps, active: 'app', apiPath: heroCopyEn.apiPath } });
    const pres = w.findAll('pre');
    expect(pres.map(p => p.element.textContent)).toEqual([apiJson('message', heroCopyEn.ask), apiJson('reply', heroCopyEn.answer)]);
    for (const pre of pres) {
      expect(pre.classes()).toEqual(expect.arrayContaining(['whitespace-pre-wrap', '[overflow-wrap:anywhere]']));
    }
    expect(w.text()).not.toMatch(/\b[A-Z]+(?:_[A-Z]+)+\b/);
  });

  it('draws the app tab URL with the one-line URL bar', () => {
    const w = mount(ChannelPanel, { props: { ...channelProps, active: 'app', apiPath: heroCopyEn.apiPath } });
    expect(w.findComponent({ name: 'MockUrlBar' }).exists()).toBe(true);
    expect(w.text()).toContain(heroCopyEn.apiPath.replace(/^\w+ /, ''));
  });

  it('shows the data-plane call in the app tab', () => {
    const w = mount(ChannelPanel, { props: { ...channelProps, active: 'app', apiPath: 'POST /api/v1/agents/shop-support/runs' } });
    expect(w.text()).toContain('/api/v1/agents/shop-support/runs');
    expect(w.text()).toContain(heroCopyEn.ask);
    expect(w.text()).toContain(heroCopyEn.answer);
    expect(w.find('.chat-bubble').exists()).toBe(false);
  });

  it('puts the channel tablist beside the picture, controlling its tabpanel', () => {
    const w = mount(ChannelPanel, { props: { ...channelProps, active: 'app', apiPath: heroCopyEn.apiPath } });
    const list = w.find('[role="tablist"]');
    expect(list.attributes('aria-label')).toBe(heroCopyEn.tabsLabel);
    expect(list.element.closest('[role="img"]')).toBeNull();
    const panel = w.find('[role="tabpanel"]');
    const selected = w.find('[role="tab"][aria-selected="true"]');
    expect(selected.text()).toBe(heroCopyEn.tabs.app);
    expect(panel.attributes('aria-labelledby')).toBe(selected.attributes('id'));
    for (const tab of w.findAll('[role="tab"]')) {
      expect(tab.attributes('aria-controls')).toBe(panel.attributes('id'));
    }
    expect(panel.attributes('tabindex')).toBeUndefined();
    expect(panel.find('[role="img"]').attributes('aria-label')).toBe(`${heroCopyEn.tabs.app}: ${heroCopyEn.ask} ${heroCopyEn.answer}`);
    expect(w.findAll('.channel-tab')).toHaveLength(3);
  });

  it('re-emits a tab pick', async () => {
    const w = mount(ChannelPanel, { props: channelProps });
    await w.findAll('[role="tab"]')[2]!.trigger('click');
    expect(w.emitted('pick')).toEqual([['try']]);
  });
});
