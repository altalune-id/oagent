import { describe, expect, it, vi } from 'vite-plus/test';
import { AI_SETUP_OPEN, requestAiSetup } from './aiSetup';

describe('requestAiSetup', () => {
  it('fires the event the setup switch listens for', () => {
    const heard = vi.fn();
    window.addEventListener(AI_SETUP_OPEN, heard);
    requestAiSetup();
    window.removeEventListener(AI_SETUP_OPEN, heard);
    expect(heard).toHaveBeenCalledTimes(1);
  });
});
