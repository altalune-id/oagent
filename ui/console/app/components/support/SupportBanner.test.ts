// @vitest-environment happy-dom
import { mount } from '@vue/test-utils';
import { describe, expect, it } from 'vitest';
import SupportBanner from './SupportBanner.vue';

const labels = { acting: 'Acting in organization', mode: 'Read-only', reason: 'Reason', renew: 'Renew', exit: 'Exit' };

describe('supportBanner', () => {
  it('shows the org, Read-only, the reason and the time left', () => {
    const w = mount(SupportBanner, { props: { orgName: 'Acme', reason: 'ticket 42', timeLeft: '43 min left', labels } });
    const text = w.text().replace(/\s+/g, ' ');
    expect(text).toContain('Acting in organization: Acme');
    expect(text).toContain('Read-only');
    expect(text).toContain('Reason: ticket 42');
    expect(text).toContain('43 min left');
    expect(w.get('[role="status"]').classes()).toEqual(expect.arrayContaining(['alert', 'alert-warning']));
  });

  it('stays one row: the reason clamps to one line with the full text on hover, and the time and dots never wrap', () => {
    const reason = 'r'.repeat(500);
    const w = mount(SupportBanner, { props: { orgName: 'Acme', reason, timeLeft: '43 min left', labels } });
    const r = w.get('[data-testid=support-reason]');
    expect(r.classes()).toEqual(expect.arrayContaining(['line-clamp-1', 'min-w-0']));
    expect(r.attributes('title')).toBe(reason);
    expect(w.get('[data-testid=support-time]').classes()).toContain('whitespace-nowrap');
    for (const dot of w.findAll('[data-testid=support-dot]')) {
      expect(dot.classes()).toContain('whitespace-nowrap');
    }
    expect(w.get('[role="status"]').classes()).toContain('alert-horizontal');
    expect(w.get('[role="status"]').classes()).not.toContain('alert-vertical');
  });

  it('emits renew and exit', async () => {
    const w = mount(SupportBanner, { props: { orgName: 'Acme', reason: 'r', timeLeft: '1 min left', labels } });
    await w.findAll('button').find(b => b.text() === 'Renew')!.trigger('click');
    await w.findAll('button').find(b => b.text() === 'Exit')!.trigger('click');
    expect(w.emitted('renew')).toHaveLength(1);
    expect(w.emitted('exit')).toHaveLength(1);
  });

  it('shows a failed exit', () => {
    const w = mount(SupportBanner, { props: { orgName: 'Acme', reason: 'r', timeLeft: '1 min left', labels, error: { message: 'Could not exit' } } });
    expect(w.text()).toContain('Could not exit');
  });
});
