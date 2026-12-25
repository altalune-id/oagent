// NOTE: the loader and the embed page may be one release apart: only add messages and fields, and ignore unknown ones.

/** Marks this protocol among a page's other messages. */
export const version = 1;

/** The fragment that tells the embed page the loader framed it. */
export const loaderHash = '#loader';

/** The handle calls that cross the frame. */
export const methods = ['open', 'close', 'hide', 'newThread', 'setConfig', 'logout', 'destroy', 'on'] as const;

/** The look and behavior options a host page may pass to the framed chat. */
export const lookKeys = ['open', 'launcher', 'locale', 'scheme', 'layout', 'side', 'theme', 'actor'] as const;

/** What the frame shows, so the loader can size it. */
export interface FrameState {
  state: 'launcher' | 'panel' | 'hidden';
  layout: string;
  side: string;
  edge: number;
  radius: number;
  /** The launcher's width in pixels. */
  width: number;
}

/** A message of this protocol, or undefined for anything else. */
export function read(data: unknown): Record<string, unknown> | undefined {
  const message = data as Record<string, unknown> | null;
  return typeof message === 'object' && message?.oagent === version ? message : undefined;
}

export function pick(from: unknown, keys: readonly string[]): Record<string, unknown> {
  const source = (typeof from === 'object' && from !== null ? from : {}) as Record<string, unknown>;
  return Object.fromEntries(keys.filter(key => source[key] !== undefined).map(key => [key, source[key]]));
}
