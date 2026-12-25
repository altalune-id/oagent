import { create } from '@bufbuild/protobuf';
import { timestampFromDate } from '@bufbuild/protobuf/wkt';
import { createPinia, setActivePinia } from 'pinia';
import { beforeEach, describe, expect, it, vi } from 'vitest';
import { useToast } from '#base/components/ui/toast';
import { WidgetConfigSchema, WidgetSchema, WidgetServerSchema } from '#gen/widget/v1/widget_pb';
import { connectError, setClient } from '#test/nuxt-globals';
import { useWidgetsStore } from '~/stores/widgets';
import { useWidgetSettings } from './useWidgetSettings';

const agentId = 'agentagentagentagent3';
const palette = { accent: '#18181b', surface: '#ffffff', text: '#18181b' };

function widgetAt(at: string, over: Record<string, unknown> = {}) {
  return create(WidgetSchema, {
    id: 'wgtwgtwgtwgtwgtwgtwg2',
    agentId,
    name: 'Help',
    enabled: true,
    allowSigned: true,
    allowedOrigins: ['https://a.example.com'],
    effectiveConfig: create(WidgetConfigSchema, { theme: { light: palette, dark: palette } }),
    updatedAt: timestampFromDate(new Date(at)),
    ...over,
  });
}

const client = { getWidget: vi.fn(), updateWidget: vi.fn() };

async function opened(over: Record<string, unknown> = {}) {
  client.getWidget.mockResolvedValue({ widget: widgetAt('2026-01-01T00:00:00Z', over), server: create(WidgetServerSchema, { canSwitchOn: true }) });
  const store = useWidgetsStore();
  await store.load(agentId);
  return { store, settings: useWidgetSettings(agentId) };
}

describe('useWidgetSettings', () => {
  beforeEach(() => {
    setActivePinia(createPinia());
    client.getWidget.mockReset();
    client.updateWidget.mockReset();
    setClient('$widgetClient', client);
  });

  it('is clean until something changes', async () => {
    const { settings } = await opened();
    expect(settings.dirty.value).toBe(false);
    settings.form.value.enabled = false;
    expect(settings.dirty.value).toBe(true);
  });

  it('saves the whole form and is clean again', async () => {
    const { settings } = await opened();
    client.updateWidget.mockResolvedValue({ widget: widgetAt('2026-01-02T00:00:00Z', { name: 'Help', enabled: false }) });
    settings.form.value.enabled = false;
    await settings.save();
    expect(client.updateWidget.mock.calls[0]![0]).toMatchObject({ enabled: false, name: 'Help', allowedOrigins: ['https://a.example.com'] });
    expect(settings.dirty.value).toBe(false);
    expect(useToast().toasts.at(-1)?.text).toBe('widget.saved');
  });

  it('offers a reload when somebody else saved first, and keeps what was typed until then', async () => {
    const { settings } = await opened();
    client.updateWidget.mockRejectedValue(connectError('WGT008'));
    settings.form.value.launcherText = 'Ask';
    await settings.save();
    expect(settings.stale.value).toBe(true);
    expect(settings.form.value.launcherText).toBe('Ask');
    expect(settings.formError.value).toBeNull();

    client.getWidget.mockResolvedValue({ widget: widgetAt('2026-01-03T00:00:00Z', { enabled: false }) });
    await settings.reload();
    expect(settings.stale.value).toBe(false);
    expect(settings.form.value.enabled).toBe(false);
    expect(settings.form.value.launcherText).toBe('');
  });

  it('keeps the offer when the reload fails', async () => {
    const { settings } = await opened();
    client.updateWidget.mockRejectedValue(connectError('WGT008'));
    await settings.save();
    client.getWidget.mockRejectedValue(connectError('GEN900'));
    await settings.reload();
    expect(settings.stale.value).toBe(true);
  });

  it('refuses nobody allowed to chat, a missing cap and a wrong color before sending', async () => {
    const { settings } = await opened();
    Object.assign(settings.form.value, { allowSigned: false, allowAnonymous: false });
    await settings.save();
    expect(settings.errors.value.who).toBe('widget.who_required');

    Object.assign(settings.form.value, { allowAnonymous: true, cap: '' });
    settings.form.value.light.accent = 'red';
    await settings.save();
    expect(settings.errors.value.daily_run_cap).toBe('widget.cap_required');
    expect(settings.errors.value.color).toBe('widget.color_invalid');
    expect(client.updateWidget).not.toHaveBeenCalled();
  });

  it('puts a refused site under the sites field', async () => {
    const { settings } = await opened();
    client.updateWidget.mockRejectedValue(connectError('WGT004', { origin: 'x', reason: 'format' }));
    settings.form.value.sites = 'x';
    await settings.save();
    expect(settings.errors.value.allowed_origins).toBeTruthy();
    expect(settings.formError.value).toBeNull();
  });

  it('shows another refusal on the form', async () => {
    const { settings } = await opened();
    client.updateWidget.mockRejectedValue(connectError('WGT007', { reason: 'no_cost_limit' }));
    await settings.save();
    expect(settings.formError.value).not.toBeNull();
    expect(settings.busy.value).toBe(false);
  });
});
