import { describe, expect, it } from 'vitest';
import { connectOutcome } from './connectOutcome';

describe('connectOutcome', () => {
  it('maps every outcome', () => {
    expect(connectOutcome(undefined)).toBeNull();
    expect(connectOutcome('ok')).toEqual({ tone: 'success', key: 'integrations.connected' });
    expect(connectOutcome('cancelled')).toEqual({ tone: 'info', key: 'integrations.connect_cancelled' });
    expect(connectOutcome('expired')).toEqual({ tone: 'error', key: 'apperror.MCS009_expired', code: 'MCS009' });
    expect(connectOutcome('target_conflict')).toEqual({ tone: 'error', key: 'apperror.MCS009_target_conflict', code: 'MCS009' });
    expect(connectOutcome('whatever')).toEqual({ tone: 'error', key: 'apperror.MCS009_failed', code: 'MCS009' });
    expect(connectOutcome('')).toEqual({ tone: 'error', key: 'apperror.MCS009_failed', code: 'MCS009' });
  });
});
