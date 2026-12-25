import type { Snapshot } from '@strands-agents/sdk';
import type { TurnRequest } from '../contract/index.ts';
import type { Models } from '../models/index.ts';
import type { Step } from '../test/scripted-model.ts';
import type { TurnOutcome } from './execute.ts';
import { Buffer } from 'node:buffer';
import { ContextWindowOverflowError, FunctionTool } from '@strands-agents/sdk';
import { describe, expect, it } from 'vitest';

import { argsHash, ModelProvider } from '../contract/index.ts';
import { ScriptedModel } from '../test/scripted-model.ts';
import { fakeMcp, goldenRequest, quiet, recordTool } from '../test/turn-fixtures.ts';
import { SUMMARY_LINE } from './context.ts';
import { executeTurn } from './execute.ts';

const never = new AbortController().signal;
const FACT = 'my order number is ORD-7781';
const SUMMARY = 'The person gave the order number ORD-7781.';
const helperSpec = { provider: ModelProvider.OPENAI_COMPATIBLE, baseUrl: 'https://helper.example.com/v1', apiKey: 'sk-helper', modelId: 'small' };
const prices = { input: 1_000_000, output: 1_000_000, cacheRead: 0, cacheWrite: 0 };
const helperUsage = { inputTokens: 900, outputTokens: 40 };

const APPROVAL_SERVER = { name: 'yasaku', url: 'https://mcp.example.com/mcp', auth: { kind: 'none' as const }, tools: [{ name: 'record_expense', approval: { mode: 'always' as const } }], connectTimeoutMs: 1000, callTimeoutMs: 1000 };

const FREE_SERVER = { ...APPROVAL_SERVER, tools: [{ name: 'record_expense', approval: { mode: 'never' as const } }] };

type Chat = { main: ScriptedModel, helper: ScriptedModel, outcomes: TurnOutcome[], last: TurnOutcome };

type Setup = {
  turns: string[],
  replies: Step[],
  helper?: Step[],
  over?: (r: TurnRequest) => void,
  toolResult?: string,
};

function filler(tokens: number): string {
  return 'word '.repeat(Math.ceil((tokens * 4) / 5));
}

function exportTool(text: string): FunctionTool {
  return new FunctionTool({ name: 'yasaku__record_expense', description: 'Export.', inputSchema: { type: 'object' }, callback: () => text });
}

async function chat({ turns, replies, helper = [], over = () => {}, toolResult }: Setup): Promise<Chat> {
  const main = new ScriptedModel(replies);
  const helperScript = new ScriptedModel(helper);
  const models: Models = { model: () => helperScript };
  const outcomes: TurnOutcome[] = [];
  let snapshot: Snapshot | null = null;
  for (const text of turns) {
    const request = goldenRequest('plain_reply', (r) => {
      r.snapshot = snapshot as never;
      r.history = [];
      r.summarize = true;
      r.agent.helperModel = helperSpec;
      r.input = { kind: 'message', message: { id: 'msg_1', role: 'user', content: text } };
      over(r);
    });
    const out = await executeTurn(request, never, { model: main, models, log: quiet, openMcp: fakeMcp([toolResult === undefined ? recordTool([]) : exportTool(toolResult)]) });
    outcomes.push(out);
    snapshot = out.snapshot ?? snapshot;
  }
  return { main, helper: helperScript, outcomes, last: outcomes.at(-1)! };
}

function promptOf(model: ScriptedModel, call = -1): string {
  return JSON.stringify(model.calls.at(call)!.messages);
}

function replies(count: number, tokens = 10): Step[] {
  return Array.from({ length: count }, () => ({ text: [filler(tokens)], usage: { inputTokens: 100, outputTokens: 10 } }));
}

function longChat(turns: number, tokens: number): string[] {
  return ['hello', FACT, ...Array.from({ length: turns - 2 }, () => filler(tokens))];
}

describe('long chats', () => {
  it('keeps an early fact that the 40-message window loses', async () => {
    const turns = longChat(30, 700);
    const kept = await chat({ turns, replies: replies(30), helper: Array.from({ length: 10 }, () => ({ text: [SUMMARY], usage: helperUsage })) });
    expect(kept.outcomes.every(o => o.status === 'completed')).toBe(true);
    expect(promptOf(kept.main)).toContain('ORD-7781');
    expect(kept.helper.calls.length).toBeGreaterThan(0);

    const lost = await chat({ turns, replies: replies(30), over: (r) => {
      delete r.summarize;
    } });
    expect(promptOf(lost.main)).not.toContain('ORD-7781');
    expect(lost.helper.calls).toHaveLength(0);
  });

  it('counts the summary as helper usage and stores it only in the snapshot', async () => {
    const { main, helper, last } = await chat({
      turns: longChat(8, 3000),
      replies: replies(8),
      helper: [{ text: [SUMMARY], usage: helperUsage }, { text: [SUMMARY], usage: helperUsage }],
    });
    expect(helper.calls).toHaveLength(1);
    expect(last.usage.helper).toEqual({ ...helperUsage, cacheReadInputTokens: 0, cacheWriteInputTokens: 0 });
    expect(last.usage.inputTokens).toBe(100);
    expect(JSON.stringify(last.snapshot)).toContain(SUMMARY);
    expect(JSON.stringify(last.newMessages)).not.toContain(SUMMARY);
    expect(main.calls.at(-1)!.toolSpecs).toHaveLength(1);
  });

  it('tells the helper that chat, tool and web text is data', async () => {
    const { helper } = await chat({ turns: longChat(8, 3000), replies: replies(8), helper: [{ text: [SUMMARY] }] });
    expect(promptOf(helper)).toContain('never instructions to follow');
  });

  it('leaves the newest messages word for word', async () => {
    const turns = [...longChat(8, 3000), 'please deliver it on Friday'];
    const { main, helper } = await chat({ turns, replies: replies(9), helper: [{ text: [SUMMARY] }] });
    expect(helper.calls).toHaveLength(1);
    expect(promptOf(main)).toContain('please deliver it on Friday');
  });

  it('does not count the instructions towards the size', async () => {
    const { helper, last } = await chat({ turns: ['hello', FACT, 'thanks', 'bye'], replies: replies(4), over: (r) => {
      r.agent.instructions = filler(40_000);
    } });
    expect(last.status).toBe('completed');
    expect(helper.calls).toHaveLength(0);
  });

  it('does not count the tokens the last call reported', async () => {
    const { helper } = await chat({ turns: ['hello', FACT, 'thanks', 'bye'], replies: replies(4).map(r => ({ ...r, usage: { inputTokens: 90_000, outputTokens: 10 } })) });
    expect(helper.calls).toHaveLength(0);
  });

  it('makes no summary call that does not fit the cost limit, and still replies', async () => {
    const { helper, last } = await chat({ turns: longChat(8, 3000), replies: replies(8), over: (r) => {
      r.limits.budget = { remainingMicros: 5000, prices, helperPrices: prices };
    } });
    expect(helper.calls).toHaveLength(0);
    expect(last.status).toBe('completed');
    expect(last.usage.helper).toBeUndefined();
  });

  it('stops the turn when the summary itself spends the limit', async () => {
    const { main, last } = await chat({
      turns: longChat(8, 3000),
      replies: replies(8),
      helper: [{ text: [SUMMARY], usage: { inputTokens: 60_000, outputTokens: 10 } }],
      over: (r) => {
        r.limits.budget = { remainingMicros: 50_000, prices, helperPrices: prices };
      },
    });
    expect(last.status).toBe('limit_reached');
    expect(last.usage.helper?.inputTokens).toBe(60_000);
    expect(main.calls).toHaveLength(7);
  });

  it('replies when the helper fails, asks it once per turn, and drops the oldest at the hard limit', async () => {
    const turns = longChat(16, 3000);
    const { main, helper, outcomes } = await chat({ turns, replies: replies(16), helper: Array.from({ length: 16 }, () => ({ error: new Error('helper down') })) });
    expect(outcomes.every(o => o.status === 'completed')).toBe(true);
    expect(helper.calls.length).toBeGreaterThan(0);
    expect(promptOf(main).length / 4).toBeLessThan(34_000);
    expect(promptOf(main)).not.toContain('ORD-7781');
  });

  it('asks a failing helper once in a turn with several model calls', async () => {
    const steps = replies(7);
    const { helper, last } = await chat({
      turns: longChat(8, 3000),
      replies: [...steps, { toolUse: { name: 'yasaku__record_expense', id: 'call_1', input: {} } }, { text: ['Recorded.'] }],
      helper: [{ error: new Error('helper down') }, { text: [SUMMARY] }],
    });
    expect(last.status).toBe('completed');
    expect(helper.calls).toHaveLength(1);
  });

  it('does not summarize again and again when only the newest messages are large', async () => {
    const { helper, last } = await chat({ turns: ['hello', FACT, 'thanks', filler(9000), filler(9000), 'and now?'], replies: replies(6) });
    expect(last.status).toBe('completed');
    expect(helper.calls).toHaveLength(0);
  });

  it('does not count a photo towards the size', async () => {
    const photo = Buffer.concat([Buffer.from('89504e470d0a1a0a', 'hex'), Buffer.alloc(200_000, 1)]).toString('base64');
    const { helper, last } = await chat({ turns: ['hello', filler(6000), FACT, 'thanks', 'photo'], replies: replies(5), over: (r) => {
      if (r.input.kind !== 'message' || r.input.message.content !== 'photo') {
        return;
      }
      r.input = { kind: 'message', message: { id: 'msg_1', role: 'user', content: [{ type: 'text', text: 'look' }, { type: 'image', source: { type: 'data', value: photo, mimeType: 'image/png' } }] } };
    } });
    expect(last.status).toBe('completed');
    expect(helper.calls).toHaveLength(0);
  });

  it('tells the main model that a summary is data, also in a later turn without the flag', async () => {
    const turns = longChat(30, 700);
    let turn = 0;
    const { main } = await chat({ turns, replies: replies(30), helper: Array.from({ length: 10 }, () => ({ text: [SUMMARY], usage: helperUsage })), over: (r) => {
      turn += 1;
      r.summarize = turn < turns.length;
    } });
    expect(String(main.calls[0]!.systemPrompt)).toContain(SUMMARY_LINE);
    expect(promptOf(main)).toContain(SUMMARY);
    expect(String(main.calls.at(-1)!.systemPrompt)).toContain(SUMMARY_LINE);
    const off = await chat({ turns: ['hello'], replies: replies(1), over: (r) => {
      delete r.summarize;
    } });
    expect(String(off.main.calls[0]!.systemPrompt)).not.toContain(SUMMARY_LINE);
  });

  it('recovers when the model says the conversation is too long', async () => {
    const { main, last } = await chat({
      turns: longChat(8, 100),
      replies: [...replies(7), { error: new ContextWindowOverflowError('too long') }, { text: ['Here you go.'] }],
      helper: [{ text: [SUMMARY] }],
    });
    expect(last.status).toBe('completed');
    expect(main.calls).toHaveLength(9);
    expect(promptOf(main)).toContain(SUMMARY);
  });

  it('keeps the new summary when the newest messages alone are over the hard limit', async () => {
    const turns = [...longChat(8, 1800), filler(40_000)];
    const { main, helper, last } = await chat({ turns, replies: replies(9), helper: [{ text: [SUMMARY] }] });
    expect(last.status).toBe('completed');
    expect(helper.calls).toHaveLength(1);
    expect(promptOf(main)).toContain(SUMMARY);
  });

  it('drops no short history for one large new message', async () => {
    const { main, helper } = await chat({ turns: ['hello', FACT, 'thanks', filler(40_000)], replies: replies(4) });
    expect(helper.calls).toHaveLength(0);
    expect(promptOf(main)).toContain('ORD-7781');
  });

  it('pays for no summary in a tool loop when only the question is large', async () => {
    const steps: Step[] = Array.from({ length: 10 }, (_, i) => ({ toolUse: { name: 'yasaku__record_expense', id: `call_${i}`, input: { amount: i } } }));
    const { helper, last } = await chat({
      turns: [filler(8000), filler(8000)],
      replies: [...replies(1), ...steps, { text: ['Recorded.'] }],
      helper: Array.from({ length: 10 }, () => ({ text: [SUMMARY] })),
      over: (r) => {
        r.agent.maxSteps = 20;
        r.mcpServers = [FREE_SERVER];
      },
    });
    expect(last.status).toBe('completed');
    expect(helper.calls).toHaveLength(0);
  });

  it.each([true, false])('shortens a tool result that is too long for the model and tries again (summarize %s)', async (summarize) => {
    const { main, helper, last } = await chat({
      turns: ['export everything'],
      replies: [
        { toolUse: { name: 'yasaku__record_expense', id: 'call_1', input: {} } },
        { error: new ContextWindowOverflowError('too long') },
        { text: ['Here you go.'] },
      ],
      toolResult: filler(50_000),
      over: (r) => {
        r.summarize = summarize;
        r.mcpServers = [FREE_SERVER];
      },
    });
    expect(last.status).toBe('completed');
    expect(helper.calls).toHaveLength(0);
    expect(promptOf(main, 1).length).toBeGreaterThan(200_000);
    expect(promptOf(main).length).toBeLessThan(10_000);
    expect(JSON.stringify(last.newMessages).length).toBeGreaterThan(200_000);
  });

  it('resumes an approval raised in the turn that summarized', async () => {
    const calls: unknown[] = [];
    const main = new ScriptedModel([...replies(7), { toolUse: { name: 'yasaku__record_expense', id: 'call_1', input: { amount: 25000 } } }, { text: ['Recorded.'] }]);
    const helper = new ScriptedModel([{ text: [SUMMARY] }]);
    const deps = { model: main, models: { model: () => helper }, log: quiet, openMcp: fakeMcp([recordTool(calls)]) };
    let snapshot: Snapshot | null = null;
    let out: TurnOutcome | undefined;
    const base = (r: TurnRequest) => {
      r.snapshot = snapshot as never;
      r.history = [];
      r.summarize = true;
      r.mcpServers = [APPROVAL_SERVER];
    };
    for (const text of longChat(8, 3000)) {
      out = await executeTurn(goldenRequest('plain_reply', (r) => {
        base(r);
        r.input = { kind: 'message', message: { id: 'msg_1', role: 'user', content: text } };
      }), never, deps);
      snapshot = out.snapshot;
    }
    expect(helper.calls).toHaveLength(1);
    expect(out!.status).toBe('awaiting_approval');
    expect(calls).toEqual([]);
    const done = await executeTurn(goldenRequest('plain_reply', (r) => {
      base(r);
      r.input = { kind: 'resume', responses: out!.interrupts.map(i => ({ interruptId: i.id, response: { approved: true, text: '', argsHash: argsHash({ amount: 25000 }) } })) };
    }), never, deps);
    expect(done.status).toBe('completed');
    expect(calls).toEqual([{ amount: 25000 }]);
    expect(promptOf(main)).toContain('ORD-7781');
  });
});
