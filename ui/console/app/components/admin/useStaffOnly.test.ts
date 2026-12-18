import { createPinia, setActivePinia } from 'pinia';
import { beforeEach, describe, expect, it, vi } from 'vitest';
import { navigateTo, setClient } from '#test/nuxt-globals';
import { useStaffOnly } from './useStaffOnly';

function whoami(me: Record<string, unknown> | null) {
  setClient('$authClient', { whoami: me ? vi.fn().mockResolvedValue(me) : vi.fn().mockRejectedValue(new Error('401')) });
}

describe('useStaffOnly', () => {
  beforeEach(() => {
    setActivePinia(createPinia());
  });

  it('lets staff stay', async () => {
    whoami({ source: 'oidc', userId: 'u1', staff: true });
    expect(await useStaffOnly()).toBe(true);
    expect(navigateTo).not.toHaveBeenCalled();
  });

  it('sends anyone else home', async () => {
    for (const me of [{ source: 'oidc', userId: 'u1', staff: false }, null]) {
      setActivePinia(createPinia());
      navigateTo.mockClear();
      whoami(me);
      expect(await useStaffOnly()).toBe(false);
      expect(navigateTo).toHaveBeenCalledWith('/', { replace: true });
    }
  });
});
