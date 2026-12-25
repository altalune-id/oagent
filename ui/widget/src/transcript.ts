import type { AgUiEvent } from '#base/lib/agui/sse';
import type { Card } from './card';

import { readCard } from './card';
import { translate } from './i18n';

export type ToolState = 'running' | 'done' | 'failed' | 'declined';
export type Item
  = | { kind: 'message', id: string, role: 'user' | 'assistant', text: string, done?: boolean }
    | { kind: 'tool', id: string, state: ToolState, text: string }
    | { kind: 'card', id: string, text: string, card: Card };

const toolKeys = { running: 'toolRunning', done: 'toolDone', failed: 'toolFailed', declined: 'toolDeclined' } as const;

const str = (value: unknown): string => (typeof value === 'string' ? value : '');

function setTool(items: Item[], id: string, state: ToolState, label: string, locale?: string): void {
  const next: Item = { kind: 'tool', id, state, text: label || translate(locale, toolKeys[state]) };
  const at = items.findIndex(item => item.kind === 'tool' && item.id === id);
  if (at < 0) {
    items.push(next);
  } else {
    items[at] = next;
  }
}

function settleTool(items: Item[], id: string, content: unknown, locale?: string): void {
  if (!items.some(item => item.kind === 'tool' && item.id === id)) {
    return;
  }
  let result: { state?: unknown, label?: unknown } = {};
  try {
    result = JSON.parse(str(content)) as typeof result;
  } catch {
    // NOTE: an unreadable result reads as failed.
  }
  const state = result?.state === 'done' || result?.state === 'declined' ? result.state : 'failed';
  setTool(items, id, state, state === 'done' ? str(result.label) : '', locale);
}

// NOTE: an id used in an earlier turn may come again, so only this turn is searched.
function setCard(items: Item[], id: string, content: unknown): void {
  const card = readCard(content);
  if (!id || !card) {
    return;
  }
  const next: Item = { kind: 'card', id, text: card.fallback, card };
  const turn = items.findLastIndex(item => item.kind === 'message' && item.role === 'user');
  const at = items.findIndex((item, i) => i > turn && item.kind === 'card' && item.id === id);
  if (at >= 0) {
    items[at] = next;
    return;
  }
  const call = str((content as { toolCallId?: unknown }).toolCallId);
  const under = items.findIndex((item, i) => i > turn && item.kind === 'tool' && item.id === call);
  items.splice(under < 0 ? items.length : under + 1, 0, next);
}

/** Applies one stream event; a replayed message or call replaces itself. */
export function applyEvent(items: Item[], event: AgUiEvent, locale?: string): void {
  const message = items.findLast(item => item.kind === 'message' && item.id === event.messageId);
  switch (event.type) {
    case 'TEXT_MESSAGE_START':
      // NOTE: an id used before may come again; only this turn's unfinished message is a replay.
      if (message?.kind === 'message' && !message.done && items.indexOf(message) > items.findLastIndex(item => item.kind === 'message' && item.role === 'user')) {
        message.text = '';
      } else {
        items.push({ kind: 'message', id: str(event.messageId), role: 'assistant', text: '' });
      }
      break;
    case 'TEXT_MESSAGE_END':
      if (message?.kind === 'message') {
        message.done = true;
      }
      break;
    case 'TEXT_MESSAGE_CONTENT':
      if (message) {
        message.text += str(event.delta);
      }
      break;
    case 'TOOL_CALL_START':
      setTool(items, str(event.toolCallId), 'running', str(event.toolCallName), locale);
      break;
    case 'TOOL_CALL_RESULT':
      settleTool(items, str(event.toolCallId), event.content, locale);
      break;
    case 'ACTIVITY_SNAPSHOT':
      if (event.activityType === 'a2ui-surface') {
        setCard(items, str(event.messageId), event.content);
      }
      break;
  }
}

interface StoredMessage {
  id?: unknown;
  role?: unknown;
  content?: unknown;
  toolCallId?: unknown;
  toolCalls?: { id?: unknown, function?: { name?: unknown } }[];
  card?: unknown;
}

export function historyItems(messages: unknown[], locale?: string): Item[] {
  const items: Item[] = [];
  for (const message of messages as (StoredMessage | undefined)[]) {
    const role = message?.role;
    if (role === 'user' || role === 'assistant') {
      const text = str(message!.content);
      if (text) {
        items.push({ kind: 'message', id: str(message!.id), role, text, done: true });
      }
      for (const call of message!.toolCalls ?? []) {
        setTool(items, str(call.id), 'running', str(call.function?.name), locale);
      }
    } else if (role === 'tool') {
      settleTool(items, str(message!.toolCallId), message!.content, locale);
      if (message!.card) {
        setCard(items, `card_${str(message!.toolCallId)}`, message!.card);
      }
    }
  }
  return items;
}
