import { describe, expect, it, vi } from 'vitest';
import { createStore } from './storage';
import { memoryStorage } from './testing/server';

describe('createStore', () => {
  it('ignores what it cannot read back', () => {
    const raw = memoryStorage();
    const store = createStore('wg1', raw);
    for (const value of ['not json', 'null', '{"current":{"thread":"a b"}}', '{"current":5}']) {
      raw.setItem('oagent:widget:wg1:chats:anon', value);
      expect(store.chats('anon')).toBeUndefined();
    }
  });

  it('keeps a value in memory when the write fails', () => {
    const raw = memoryStorage();
    raw.setItem = () => {
      throw new Error('quota');
    };
    const store = createStore('wg1', raw);
    store.setSecret('wvs_a');
    expect(store.secret()).toBe('wvs_a');
  });

  it('falls back to memory when the browser refuses localStorage itself', () => {
    vi.stubGlobal('localStorage', undefined);
    Object.defineProperty(globalThis, 'localStorage', {
      configurable: true,
      get: () => {
        throw new Error('denied');
      },
    });
    const store = createStore('wg1');
    store.setSecret('wvs_a');
    expect(store.secret()).toBe('wvs_a');
    store.clear();
    expect(store.secret()).toBeUndefined();
    vi.unstubAllGlobals();
  });
});
