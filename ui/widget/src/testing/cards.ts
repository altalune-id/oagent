export function content(component: object, extra: { catalogId?: string, version?: string, fallback?: string, call?: string } = {}): object {
  return {
    toolCallId: extra.call ?? 'v_c1',
    fallback: extra.fallback ?? 'Order: A-1',
    a2ui_operations: [{
      version: extra.version ?? '1.0',
      createSurface: { surfaceId: 'card_v_c1', catalogId: extra.catalogId ?? 'urn:oagent:cards:v1', components: [{ id: 'root', ...component }] },
    }],
  };
}

export const detail = (title: string) => ({ component: 'DetailCard', title, fields: [{ label: 'Total', kind: 'money', value: '25000', currency: 'IDR' }] });

export function snapshot(body: object, call = 'v_c1'): { type: string, [field: string]: unknown } {
  return { type: 'ACTIVITY_SNAPSHOT', messageId: `card_${call}`, activityType: 'a2ui-surface', replace: true, content: body };
}
