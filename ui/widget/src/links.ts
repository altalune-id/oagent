/** The URL when it is an https or mailto link without credentials, else undefined. */
export function safeUrl(value: unknown): string | undefined {
  if (typeof value !== 'string' || !/^(?:https:\/\/|mailto:)/i.test(value)) {
    return undefined;
  }
  let url: URL;
  try {
    url = new URL(value);
  } catch {
    return undefined;
  }
  const allowed = (url.protocol === 'https:' || url.protocol === 'mailto:') && !url.username && !url.password;
  return allowed ? url.href : undefined;
}
