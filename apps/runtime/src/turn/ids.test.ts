import type { TurnRequest } from '../contract/index.ts';
import type { Step } from '../test/scripted-model.ts';
import { FunctionTool } from '@strands-agents/sdk';
import { describe, expect, it } from 'vitest';

import { createModels } from '../models/index.ts';
import { ScriptedModel } from '../test/scripted-model.ts';
import { fakeMcp, goldenRequest, pendingSnapshot, quiet } from '../test/turn-fixtures.ts';
import { createRunTurn } from './index.ts';
import { SDK_VERSION } from './snapshot.ts';

type Event = Record<string, any>;

const args = { amount: 25000, account: 'cash', note: 'lunch' };

async function turn(name: string, steps: Step[], edit?: (r: TurnRequest) => void): Promise<Event[]> {
  const tool = new FunctionTool({ name: 'yasaku__record_expense', description: 'Record an expense.', inputSchema: { type: 'object' } as never, callback: () => ({ id: 'exp_1' }) });
  // NOTE: the model takes its steps out of the list it is given.
  const model = new ScriptedModel(structuredClone(steps));
  const runTurn = createRunTurn({ models: createModels(), log: quiet, modelFor: () => model, openMcp: fakeMcp([tool]) });
  const events: Event[] = [];
  await runTurn(goldenRequest(name, edit), async (e) => {
    events.push(JSON.parse(JSON.stringify(e)) as Event);
  }, new AbortController().signal);
  return events;
}

const streamed = (events: Event[]) => events.filter(e => e.type === 'TEXT_MESSAGE_START' || e.type === 'TOOL_CALL_RESULT').map(e => e.messageId as string);
const appended = (events: Event[]) => (events.at(-1)!.messagesAppended as Event[]).filter(m => m.role !== 'user').map(m => m.id as string);
const reply: Step[] = [{ text: ['Hi'] }];
const toolThenReply: Step[] = [{ toolUse: { name: 'yasaku__record_expense', id: 'call_1', input: args } }, { text: ['Recorded.'] }];

describe('message ids', () => {
  it('are unique across two turns of one thread, even with the same run id', async () => {
    const first = await turn('plain_reply', reply);
    const second = await turn('plain_reply', reply);
    expect(streamed(first)[0]).toMatch(/^msg_[0-9a-f]{12}_asst_1$/);
    expect(streamed(second)[0]).toMatch(/^msg_[0-9a-f]{12}_asst_1$/);
    expect(streamed(second)[0]).not.toBe(streamed(first)[0]);
  });

  it('are the same in the live stream and in messagesAppended', async () => {
    const events = await turn('tool_call', toolThenReply);
    const live = streamed(events);
    expect(live).toHaveLength(2);
    expect(appended(events)).toEqual(expect.arrayContaining(live));
    const part = live[1]!.split('_')[1]!;
    expect(appended(events)).toEqual([`msg_${part}_asst_1`, `msg_${part}_tool_call_1`, `msg_${part}_asst_2`]);
  });

  it('do not repeat when a turn resumes after an approval', async () => {
    const before = await turn('tool_call', toolThenReply);
    const snapshot = await pendingSnapshot('oagent:approval', { thread: 't0193a2b4c5d67e8f9a0b1c2d3e4f5a6b', agentVersion: 3, sdk: SDK_VERSION }, args);
    const resumed = await turn('approval_resume_approved', reply, (r) => {
      r.snapshot = snapshot as never;
    });
    expect(streamed(resumed).length).toBeGreaterThan(0);
    expect(appended(resumed)).toEqual(expect.arrayContaining(streamed(resumed)));
    for (const id of streamed(resumed)) {
      expect(appended(before)).not.toContain(id);
    }
  });
});
