import type { JsonObject, JsonValue } from '@bufbuild/protobuf';
import { create } from '@bufbuild/protobuf';
import { describe, expect, it } from 'vitest';
import { IdentityKind } from '#gen/enduser/v1/enduser_pb';
import { RunSchema, RunStatus, ThreadMessageSchema, ThreadSchema } from '#gen/thread/v1/thread_pb';
import { toItems as itemsOf, maskedLabel, runStatus, skipReason, toThread as threadOf, toRunSummary, wireLabel } from './fromWire';

const t = (key: string, params?: Record<string, unknown>) => (params ? `${key}|${JSON.stringify(params)}` : key);
const toThread = (th: Parameters<typeof threadOf>[0]) => threadOf(th, t);
const toItems = (messages: Parameters<typeof itemsOf>[0], runs: Parameters<typeof itemsOf>[1]) => itemsOf(messages, runs, t);

describe('thread wire mapping', () => {
  it('titles a thread with no person by its channel, so a group never has an empty title', () => {
    expect(threadOf(create(ThreadSchema, { id: 't', kind: 'group' }), t).title).toBe('threads.kind_whatsapp_group');
    expect(threadOf(create(ThreadSchema, { id: 't', kind: 'try', endUserLabel: 'API user ·…9MAR', endUserIdentityKind: IdentityKind.API_USER }), t).title).toBe('try.title');
  });

  it('labels a person from the structured fields in the viewer\'s locale, else the server label, never a full number', () => {
    expect(wireLabel({ displayName: 'Sari', identityKind: IdentityKind.WA_PHONE, identityHint: '90' }, 'ignored', t)).toBe('Sari');
    expect(wireLabel({ displayName: '', identityKind: IdentityKind.WA_PHONE, identityHint: '90' }, '…90', t)).toBe('person.masked|{"kind":"person.kind_wa_phone","hint":"90"}');
    expect(wireLabel({ displayName: '', identityKind: IdentityKind.UNSPECIFIED, identityHint: '' }, 'WhatsApp +62 812-3456-5521', t)).toBe('WhatsApp …5521');
    expect(wireLabel({ displayName: 'Budi 0812 3456 7890', identityKind: IdentityKind.WA_PHONE, identityHint: '90' }, '', t)).toBe('Budi …7890');
    const th = threadOf(create(ThreadSchema, { id: 't', kind: 'dm', endUserLabel: '…90', endUserIdentityKind: IdentityKind.WA_PHONE, endUserIdentityHint: '90' }), t);
    expect(th.title).toBe('person.masked|{"kind":"person.kind_wa_phone","hint":"90"}');
    const [said] = itemsOf([create(ThreadMessageSchema, { seq: 1n, role: 'user', speakerLabel: 'Sari', speakerDisplayName: 'Sari', speakerIdentityKind: IdentityKind.WA_LID, message: { content: 'hai' } })], [], t);
    expect(said).toMatchObject({ kind: 'user', speaker: 'Sari' });
  });

  it('masks any phone number in a label, keeping its last four digits', () => {
    expect(maskedLabel('WhatsApp · +62 812-3456-5521')).toBe('WhatsApp · …5521');
    expect(maskedLabel('WhatsApp ·…5521')).toBe('WhatsApp ·…5521');
  });

  it('maps statuses, with unspecified meaning no open run', () => {
    expect(runStatus(RunStatus.UNSPECIFIED)).toBeUndefined();
    expect(runStatus(RunStatus.LIMIT_REACHED)).toBe('limit_reached');
  });

  it('maps a thread with its kind, masked label and no transcript yet, and an unknown kind as API', () => {
    expect(toThread(create(ThreadSchema, { id: 't', kind: 'group', endUserLabel: '', runCount: 2n }))).toMatchObject({ kind: 'whatsapp_group', title: 'threads.kind_whatsapp_group', people: [], status: undefined, runs: 2, items: [], createdAt: new Date(0) });
    expect(toThread(create(ThreadSchema, { id: 't', kind: 'other' })).kind).toBe('api');
  });

  it('sums a run\'s helper tokens apart from the main tokens, zero without usage', () => {
    expect(toRunSummary(create(RunSchema, { id: 'r', usage: { inputTokens: 10n, helperInputTokens: 300n, helperOutputTokens: 20n, helperCacheReadTokens: 5n, helperCacheWriteTokens: 1n } }), 'T')).toMatchObject({ tokens: 10, helperTokens: 326 });
    expect(toRunSummary(create(RunSchema, { id: 'r' }), 'T')).toMatchObject({ helperTokens: 0 });
  });

  it('keeps a run unpriced without cost micros, and its error code', () => {
    expect(toRunSummary(create(RunSchema, { id: 'r', status: RunStatus.FAILED, errorCode: 'RUN005' }), 'T')).toMatchObject({ status: 'failed', unpriced: true, estimated: false, tokens: 0, seconds: 0, costCents: 0, detail: { key: 'runstatus.detail_error', params: { code: 'RUN005' } }, startedAt: new Date(0) });
    expect(toRunSummary(create(RunSchema, { id: 'r', status: RunStatus.UNSPECIFIED }), 'T').status).toBe('running');
    expect(toRunSummary(create(RunSchema, { id: 'r', usage: { inputTokens: 10n, embeddingTokens: 120n }, knowledgeRetrieveCalls: 2, knowledgeRetrieveMs: 340n, knowledgePassages: 7 }), 'T')).toMatchObject({ tokens: 10, embeddingTokens: 120, retrieveCalls: 2, retrieveMs: 340, retrievePassages: 7 });
    expect(toRunSummary(create(RunSchema, { id: 'r' }), 'T')).toMatchObject({ embeddingTokens: 0, retrieveCalls: 0, retrieveMs: 0, retrievePassages: 0, transcriptionSeconds: 0, webSearchCalls: 0 });
    expect(toRunSummary(create(RunSchema, { id: 'r', usage: { inputTokens: 10n, transcriptionSeconds: 42n } }), 'T')).toMatchObject({ tokens: 10, transcriptionSeconds: 42 });
    expect(toRunSummary(create(RunSchema, { id: 'r', usage: { webSearchCalls: 3n } }), 'T').webSearchCalls).toBe(3);
    expect([toRunSummary(create(RunSchema, { id: 'r', agentVersionKind: 'draft' }), 'T').draft, toRunSummary(create(RunSchema, { id: 'r', agentVersionKind: 'published' }), 'T').draft]).toEqual([true, false]);
  });

  it('says why a completed channel run sent no reply, keeping an unknown reason generic', () => {
    const detail = (noReplyReason: string) => toRunSummary(create(RunSchema, { id: 'r', status: RunStatus.COMPLETED, noReplyReason }), 'T').detail;
    expect(['', 'no_text', 'set_reply_empty', 'step_limit', 'later'].map(detail)).toEqual([
      undefined,
      { key: 'runstatus.detail_no_reply_no_text' },
      { key: 'runstatus.detail_no_reply_set_reply_empty' },
      { key: 'runstatus.detail_no_reply_step_limit' },
      { key: 'runstatus.detail_no_reply' },
    ]);
  });

  it('shows the message of a deleted person as deleted, never their old label', () => {
    const [said] = toItems([create(ThreadMessageSchema, { seq: 1n, role: 'user', deleted: true, speakerLabel: 'Sari', message: { content: '[message deleted]' } })], []);
    expect(said).toMatchObject({ kind: 'user', deleted: true, speaker: 'endusers.deleted_person' });
  });

  it('keys items by message seq, so prepending older messages keeps every key', () => {
    const late = create(ThreadMessageSchema, { seq: 51n, role: 'user', message: { content: 'new' } });
    const early = create(ThreadMessageSchema, { seq: 50n, role: 'user', message: { content: 'old' } });
    const before = toItems([late], []).map(i => i.id);
    const after = toItems([early, late], []).map(i => i.id);
    expect(after.slice(1)).toEqual(before);
    expect(new Set(after).size).toBe(after.length);
  });

  it('maps why a channel message was skipped, keeping an unknown reason as skipped', () => {
    expect(['', 'stale', 'sender_rate', 'quota'].map(skipReason)).toEqual([undefined, 'stale', 'sender_rate', 'other']);
    expect(toItems([create(ThreadMessageSchema, { seq: 1n, role: 'user', skipReason: 'stale', message: { content: 'late' } })], [])).toEqual([{ id: 100, kind: 'user', text: 'late', speaker: undefined, skipped: 'stale', at: new Date(0) }]);
  });

  it('reads text parts, keeps odd tool arguments, and shows an orphan tool result on its own', () => {
    const items = toItems([
      create(ThreadMessageSchema, { seq: 1n, role: 'user', message: { content: [{ type: 'text', text: 'Hi ' }, { type: 'image' }, { type: 'text', text: 'there' }] } }),
      create(ThreadMessageSchema, { seq: 2n, role: 'assistant', message: { toolCalls: [{ id: 'c1', function: { name: 'a', arguments: 'not json' } }, { id: 'c2', function: { name: 'b', arguments: '[1]' } }, 'junk'] } }),
      create(ThreadMessageSchema, { seq: 3n, role: 'tool', toolCallId: 'gone', message: { content: 'late' } }),
      create(ThreadMessageSchema, { seq: 4n, role: 'system', message: { content: 'ignored' } }),
      create(ThreadMessageSchema, { seq: 5n, role: 'assistant' }),
    ], []);
    expect(items).toEqual([
      { id: 100, kind: 'user', text: 'Hi there', speaker: undefined, at: new Date(0) },
      { id: 200, kind: 'tool', name: 'a', args: { arguments: 'not json' }, result: undefined, state: 'running' },
      { id: 201, kind: 'tool', name: 'b', args: {}, result: undefined, state: 'running' },
      { id: 300, kind: 'tool', name: 'gone', args: {}, result: 'late', state: 'done' },
    ]);
  });

  it('reads a voice note as its own item: the transcript state apart from the caption, never the agent\'s note text', () => {
    const audio = (transcript?: JsonObject): JsonObject => ({ type: 'audio', id: 'wamid-1', source: { type: 'data', value: '', mimeType: 'audio/ogg' }, ...(transcript ? { metadata: { transcript } } : {}) });
    const said = (content: JsonValue, extra: JsonObject = {}) => toItems([create(ThreadMessageSchema, { seq: 1n, role: 'user', message: { content, ...extra } })], [])[0];
    expect(said([audio({ status: 'done', text: 'catat kopi', seconds: 3 })])).toMatchObject({ kind: 'user', text: '', voice: { status: 'done', text: 'catat kopi', seconds: 3 } });
    expect(said([audio({ status: 'done', text: 'catat kopi', seconds: 3 }), { type: 'text', text: 'dengar' }])).toMatchObject({ text: 'dengar', voice: { status: 'done', text: 'catat kopi', seconds: 3 } });
    expect(said([audio({ status: 'failed', reason: 'failed' })])).toMatchObject({ text: '', voice: { status: 'failed', reason: 'failed' } });
    for (const reason of ['too_long', 'too_large', 'unsupported', 'unreadable', 'over_budget', 'unpriced', 'rate_limited']) {
      expect(said([audio({ status: 'skipped', reason })])).toMatchObject({ text: '', voice: { status: 'skipped', reason } });
    }
    expect(said([audio({ status: 'skipped', text: 'stray', reason: 'too_long' })])).toMatchObject({ voice: { status: 'skipped', reason: 'too_long' } });
    expect(said([audio({ status: 'skipped', text: 'stray', reason: 'too_long' })])).not.toHaveProperty('voice.text');
    expect(said([audio({ status: 'done', seconds: 'x', text: 7, reason: 9 })])).toMatchObject({ voice: { status: 'done' } });
    expect(said([audio({ status: 'done', seconds: 'x', text: 7, reason: 9 })])).not.toHaveProperty('voice.text');
    expect(said([audio({ status: 'odd' })])).toMatchObject({ voice: {} });
    expect(said([audio({ status: 'done', text: 'x', seconds: -1 })])).not.toHaveProperty('voice.seconds');
    expect(said([audio({ status: 'done', text: 'x', seconds: Number.NaN })])).not.toHaveProperty('voice.seconds');
    expect(said([audio({ status: 'done', text: 'x', seconds: 0 })])).toMatchObject({ voice: { seconds: 0 } });
    expect(said([audio()])).toMatchObject({ text: '', voice: {} });
    expect(said([audio({ status: 'done', text: 'first' }), audio({ status: 'done', text: 'second' })])).toMatchObject({ voice: { text: 'first' } });
    expect(said([{ type: 'text', text: 'halo' }])).not.toHaveProperty('voice');
  });

  it('reads a voice note stored as text before transcription existed, keeping only its caption', () => {
    const said = (content: JsonValue) => toItems([create(ThreadMessageSchema, { seq: 1n, role: 'user', message: { content } })], [])[0];
    expect(said('[voice note]')).toMatchObject({ text: '', voice: {} });
    expect(said('[voice note] tolong cek ')).toMatchObject({ text: 'tolong cek', voice: {} });
    expect(said('halo')).toMatchObject({ text: 'halo' });
    expect(said('halo')).not.toHaveProperty('voice');
    expect(said('[voice note]s')).not.toHaveProperty('voice');
    expect(said('[audio]')).toMatchObject({ text: '[audio]' });
  });

  it('keeps the group speaker on a voice note', () => {
    const items = toItems([create(ThreadMessageSchema, { seq: 1n, role: 'user', speakerLabel: 'Budi', message: { content: [{ type: 'audio', id: 'w', metadata: { transcript: { status: 'done', text: 'oke', seconds: 2 } } }] } })], []);
    expect(items[0]).toMatchObject({ speaker: 'Budi', voice: { status: 'done', text: 'oke', seconds: 2 } });
  });
});

describe('widget and OpenAI threads', () => {
  it('keeps their own kinds and names them when no person is known', () => {
    for (const kind of ['widget', 'openai']) {
      expect(threadOf(create(ThreadSchema, { id: 't', kind }), t)).toMatchObject({ kind, title: `threads.kind_${kind}` });
    }
  });
});
