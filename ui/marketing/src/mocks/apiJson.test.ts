import { describe, expect, it } from 'vite-plus/test';
import { apiJson } from './apiJson';

describe('apiJson', () => {
  it('pretty-prints one key with two-space indent', () => {
    expect(apiJson('message', 'Is order #1042 shipped?')).toBe('{\n  "message": "Is order #1042 shipped?"\n}');
  });

  it('escapes a quote in the text', () => {
    expect(apiJson('reply', 'Say "hi"')).toBe('{\n  "reply": "Say \\"hi\\""\n}');
  });
});
