import { describe, expect, it } from 'vitest';
import { nextReset } from './resetTime';

describe('nextReset', () => {
  it('names the next midnight UTC on the reader\'s clock', () => {
    const now = new Date('2026-12-25T10:00:00Z');
    const midnight = new Date('2026-12-26T00:00:00Z');
    const want = new Intl.DateTimeFormat('en-US', { hour: 'numeric', minute: '2-digit', timeZoneName: 'short' }).format(midnight);
    expect(nextReset(now, 'en-US')).toBe(want);
  });
});
