import { createPinia, setActivePinia } from 'pinia';
import { beforeEach, describe, expect, it, vi } from 'vitest';
import { connectError, setClient } from '#test/nuxt-globals';
import { useWidgetCreate } from './useWidgetCreate';

const agent = { id: 'agentagentagentagent3', name: 'Order assistant' };
const client = { getWidget: vi.fn(), createWidget: vi.fn() };

describe('useWidgetCreate', () => {
  beforeEach(() => {
    setActivePinia(createPinia());
    client.getWidget.mockReset().mockResolvedValue({});
    client.createWidget.mockReset().mockResolvedValue({});
    setClient('$widgetClient', client);
  });

  it('creates a switched-off widget named after the agent', async () => {
    const form = useWidgetCreate(agent, () => 5);
    form.signed.value = true;
    form.sites.value = 'https://a.example.com\n';
    expect(await form.submit()).toBe(true);
    expect(client.createWidget).toHaveBeenCalledWith(expect.objectContaining({ agentId: agent.id, name: 'Order assistant', allowSigned: true, allowAnonymous: false, allowedOrigins: ['https://a.example.com'], dailyRunCap: undefined }));
    expect(client.createWidget.mock.calls[0]![0]).not.toHaveProperty('enabled', true);
  });

  it('asks who can chat, for a site, and for a cap with anonymous visitors', async () => {
    const form = useWidgetCreate(agent, () => 5);
    expect(await form.submit()).toBe(false);
    expect(form.errors.value.who).toBe('widget.who_required');
    expect(form.errors.value.allowed_origins).toBe('widget.sites_required');
    form.anonymous.value = true;
    form.cap.value = '0';
    expect(await form.submit()).toBe(false);
    expect(form.errors.value.daily_run_cap).toBe('widget.cap_required');
    expect(client.createWidget).not.toHaveBeenCalled();
  });

  it('starts with no cap and sends none, so the server applies its recommended one', async () => {
    client.createWidget.mockResolvedValue({ widget: {} });
    const form = useWidgetCreate(agent, () => 5);
    expect(form.cap.value).toBe('');
    form.anonymous.value = true;
    form.sites.value = 'https://a.example.com';
    expect(await form.submit()).toBe(true);
    expect(client.createWidget).toHaveBeenCalledWith(expect.objectContaining({ allowAnonymous: true, dailyRunCap: undefined }));
  });

  it('does not send anonymous visitors without a cost limit per reply', async () => {
    const form = useWidgetCreate(agent, () => 0);
    form.anonymous.value = true;
    form.sites.value = 'https://a.example.com';
    expect(await form.submit()).toBe(false);
    expect(form.blockedByCost.value).toBe(true);
    expect(client.createWidget).not.toHaveBeenCalled();
  });

  it('shows the server\'s refusal', async () => {
    client.createWidget.mockRejectedValue(connectError('WGT003'));
    const form = useWidgetCreate(agent, () => 5);
    form.signed.value = true;
    form.sites.value = 'https://a.example.com';
    expect(await form.submit()).toBe(false);
    expect(form.formError.value).not.toBeNull();
    expect(form.busy.value).toBe(false);
  });
});
