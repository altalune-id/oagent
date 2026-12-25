// nextReset is when the daily count starts again, midnight UTC, on the reader's clock.
export function nextReset(now: Date, locale: string): string {
  const midnight = new Date(Date.UTC(now.getUTCFullYear(), now.getUTCMonth(), now.getUTCDate() + 1));
  return new Intl.DateTimeFormat(locale, { hour: 'numeric', minute: '2-digit', timeZoneName: 'short' }).format(midnight);
}
