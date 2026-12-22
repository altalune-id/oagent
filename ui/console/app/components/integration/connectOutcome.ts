const refusals = new Set(['expired', 'forbidden', 'iss_unsupported', 'pkce_unsupported', 'resource_mismatch', 'no_refresh_token', 'narrower_scopes', 'identity_mismatch', 'target_conflict', 'failed']);

export interface ConnectOutcome { tone: 'success' | 'info' | 'error'; key: string; code?: string; }

// connectOutcome maps the ?connect= value of the callback redirect to the toast the page shows.
export function connectOutcome(value: string | undefined): ConnectOutcome | null {
  if (value === undefined) {
    return null;
  }
  if (value === 'ok') {
    return { tone: 'success', key: 'integrations.connected' };
  }
  if (value === 'cancelled') {
    return { tone: 'info', key: 'integrations.connect_cancelled' };
  }
  return { tone: 'error', key: `apperror.MCS009_${refusals.has(value) ? value : 'failed'}`, code: 'MCS009' };
}
