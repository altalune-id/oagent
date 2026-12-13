export function apiJson(key: 'message' | 'reply', text: string): string {
  return JSON.stringify({ [key]: text }, null, 2);
}
