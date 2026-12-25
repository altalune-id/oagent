import type { AgentStreamEvent, ContentBlockData, InterruptResponseContentData, JSONValue, Model, Snapshot, ToolResultBlockData } from '@strands-agents/sdk';
import type { ImageMime, TurnRequest } from '../contract/index.ts';
import type { Logger } from '../log.ts';
import type { McpTurn, Note } from '../mcp/index.ts';
import type { Models } from '../models/index.ts';
import type { MemoryOutput } from './extract.ts';
import type { TurnUsage } from './limits.ts';
import {
  AfterToolCallEvent,
  Agent,
  BeforeModelCallEvent,
  ContextWindowOverflowError,
  ExecuteToolStage,
  HookOrder,
  MaxTokensError,
  Message,
  MessageAddedEvent,
  TextBlock,
  ToolResultBlock,
} from '@strands-agents/sdk';

import { inputParts, ModelProvider } from '../contract/index.ts';
import { approvalSpecs, interventionsFor } from '../interventions/index.ts';
import { openMcpServers } from '../mcp/index.ts';
import { contextManager, needsSummaryLine, SUMMARY_LINE } from './context.ts';
import { rememberLeg } from './extract.ts';
import { injectOnFirstCall } from './firstcall.ts';
import { historyToMessages } from './history.ts';
import { KNOWLEDGE_LINE, knowledgeBlock } from './knowledge.ts';
import { BUDGET_REFUSAL, LIMIT_REPLY, overBudget, stepLimit, UsageMeter } from './limits.ts';
import { MEMORY_LINE, memoryBlock } from './memory.ts';
import { cleanSnapshot, SDK_VERSION } from './snapshot.ts';
import { webTools } from './web/index.ts';

export type TurnStatus = 'completed' | 'awaiting_approval' | 'limit_reached' | 'cancelled' | 'failed';

export type Checkpoint = {
  toolUseId: string,
  name: string,
  input: JSONValue,
  result: { status: string, content: JSONValue[] },
};

export type ToolResultReport = Checkpoint & {
  replayed: boolean,
};

export type TurnOutcome = {
  status: TurnStatus,
  stopReason: string,
  snapshot: Snapshot | null,
  usage: TurnUsage,
  newMessages: Message[],
  interrupts: { id: string, name: string, reason: JSONValue }[],
  notes: Note[],
  error?: { code: string },
  memory?: MemoryOutput,
};

export interface TurnDeps {
  model: Model;
  models?: Models;
  log: Logger;
  openMcp?: (specs: TurnRequest['mcpServers'], log: Logger) => Promise<McpTurn>;
  onEvent?: (event: AgentStreamEvent) => void | Promise<void>;
  onToolResult?: (report: ToolResultReport) => void | Promise<void>;
}

const FORMAT: Record<ImageMime, 'jpeg' | 'png' | 'webp'> = { 'image/jpeg': 'jpeg', 'image/png': 'png', 'image/webp': 'webp' };

const IMAGE_REFUSAL_STATUSES = new Set([400, 413, 415, 422]);

const IMAGE_SIZE_STATUSES = new Set([413, 415]);

type HttpError = { status: number, message?: unknown, error?: { error?: { message?: unknown } } };

function httpErrorOf(error: unknown): HttpError | undefined {
  for (let e: unknown = error, depth = 0; e && typeof e === 'object' && depth < 5; e = (e as { cause?: unknown }).cause, depth++) {
    if (typeof (e as { status?: unknown }).status === 'number') {
      return e as HttpError;
    }
  }
  return undefined;
}

function anthropicImageError(http: HttpError): boolean {
  if (IMAGE_SIZE_STATUSES.has(http.status)) {
    return true;
  }
  const message = http.error?.error?.message ?? http.message;
  return typeof message === 'string' && /\bimage/i.test(message);
}

function imageRefused(request: TurnRequest, error: unknown): boolean {
  if (error instanceof ContextWindowOverflowError) {
    return false;
  }
  const http = httpErrorOf(error);
  if (!http || !IMAGE_REFUSAL_STATUSES.has(http.status) || !inputParts(request).some(p => 'image' in p)) {
    return false;
  }
  return request.agent.model.provider !== ModelProvider.ANTHROPIC || anthropicImageError(http);
}

function inputOf(request: TurnRequest): ContentBlockData[] | InterruptResponseContentData[] {
  if (request.input.kind === 'message') {
    return inputParts(request).map(p => ('text' in p ? { text: p.text } : { image: { format: FORMAT[p.image.mime], source: { bytes: new Uint8Array(p.image.bytes) } } }));
  }
  if (request.input.kind === 'continue') {
    return [];
  }
  return request.input.responses.map(r => ({ interruptResponse: { interruptId: r.interruptId, response: r.response as JSONValue } }));
}

function statusOf(stopReason: string, interrupted: boolean, budgetHit: boolean): TurnStatus {
  if (interrupted) {
    return 'awaiting_approval';
  }
  if (budgetHit || stopReason.startsWith('limit')) {
    return 'limit_reached';
  }
  if (stopReason === 'cancelled') {
    return 'cancelled';
  }
  if (stopReason === 'refusal') {
    return 'failed';
  }
  return 'completed';
}

function isBudgetRefusal(m: Message): boolean {
  return m.role === 'assistant' && m.content.length === 1 && m.content[0]!.type === 'textBlock' && m.content[0]!.text === BUDGET_REFUSAL;
}

export async function executeTurn(request: TurnRequest, signal: AbortSignal, deps: TurnDeps): Promise<TurnOutcome> {
  const openMcp = deps.openMcp ?? openMcpServers;
  const startedAt = Date.now();
  const deadline = AbortSignal.timeout(request.limits.deadlineMs);
  const meter = new UsageMeter();
  const web = webTools(request, { usage: meter.usage, models: deps.models, log: deps.log });
  const mcp = await openMcp(request.mcpServers, deps.log);
  const cancelSignal = AbortSignal.any([signal, deadline]);
  let budgetHit = false;
  const stored = new Map(request.storedResults.map(s => [s.toolUseId, s.result]));
  const replayed = new Set<string>();

  const agent = new Agent({
    model: deps.model,
    tools: [...mcp.tools, ...web.tools],
    interventions: interventionsFor(approvalSpecs(request)),
    contextManager: contextManager(request, meter.usage, deps.models),
    retryStrategy: null,
    sandbox: false,
    printer: false,
    ...(request.snapshot === null && { messages: historyToMessages(request.history) }),
  });
  if (request.snapshot !== null) {
    agent.loadSnapshot(request.snapshot as unknown as Snapshot);
  }
  const memory = memoryBlock(request.memory?.facts ?? []);
  const knowledge = knowledgeBlock(request.knowledge ?? []);
  agent.systemPrompt = [
    request.agent.instructions,
    ...(memory === '' ? [] : [MEMORY_LINE]),
    ...(knowledge === '' ? [] : [KNOWLEDGE_LINE]),
    ...(needsSummaryLine(request, agent.messages) ? [SUMMARY_LINE] : []),
    ...mcp.promptLines,
    ...(web.promptLine === undefined ? [] : [web.promptLine]),
  ].join('\n\n');
  // NOTE: assumes no continuations; _appendContinuationMessages would report a merged message a second time.
  const added: Message[] = [];
  agent.addHook(MessageAddedEvent, (event) => {
    added.push(event.message);
  });

  agent.addMiddleware(ExecuteToolStage.Wrap, async function* (ctx, next) {
    const result = stored.get(ctx.toolUse.toolUseId);
    if (result) {
      replayed.add(ctx.toolUse.toolUseId);
      return { result: ToolResultBlock.fromJSON({ toolResult: { toolUseId: ctx.toolUse.toolUseId, ...result } as ToolResultBlockData }) };
    }
    return yield* next(ctx);
  });
  injectOnFirstCall(agent, memory, chars => meter.addInput(chars));
  injectOnFirstCall(agent, knowledge, chars => meter.addInput(chars));
  agent.addHook(BeforeModelCallEvent, (event) => {
    if (overBudget(meter.usage, request.limits.budget)) {
      budgetHit = true;
      event.cancel = BUDGET_REFUSAL;
      return;
    }
    meter.startCall(JSON.stringify(agent.messages).length + String(agent.systemPrompt ?? '').length);
  }, { order: HookOrder.SDK_LAST });
  agent.addHook(AfterToolCallEvent, async (event) => {
    if (!deps.onToolResult) {
      return;
    }
    const { toolUseId: _id, ...result } = event.result.toJSON().toolResult;
    await deps.onToolResult({
      toolUseId: event.toolUse.toolUseId,
      name: event.toolUse.name,
      input: event.toolUse.input,
      result: result as unknown as Checkpoint['result'],
      replayed: replayed.has(event.toolUse.toolUseId),
    });
  });

  const outcome = (status: TurnStatus, stopReason: string, extra: Partial<TurnOutcome> = {}): TurnOutcome => ({
    status,
    stopReason,
    snapshot: null,
    usage: meter.usage,
    newMessages: added.filter(m => !(budgetHit && isBudgetRefusal(m))),
    interrupts: [],
    notes: mcp.notes,
    ...extra,
  });

  const remember = async (done: TurnOutcome): Promise<TurnOutcome> => {
    const memory = await rememberLeg({
      request,
      status: done.status,
      budgetHit,
      added,
      usage: meter.usage,
      models: deps.models,
      remainingMs: request.limits.deadlineMs - (Date.now() - startedAt),
      signal,
      log: deps.log,
    });
    return memory === undefined ? done : { ...done, memory };
  };

  try {
    const stream = agent.stream(inputOf(request), { limits: { turns: stepLimit(request.agent.maxSteps) }, cancelSignal });
    let next = await stream.next();
    while (!next.done) {
      const event = next.value;
      if (event.type === 'modelStreamUpdateEvent') {
        const inner = event.event;
        if (inner.type === 'modelMetadataEvent' && inner.usage) {
          meter.addMetadata(inner.usage);
        }
        if (inner.type === 'modelContentBlockDeltaEvent' && inner.delta.type === 'textDelta') {
          meter.addOutput(inner.delta.text);
        }
      }
      await deps.onEvent?.(event);
      next = await stream.next();
    }
    const result = next.value;
    meter.closeCutCall();
    const interrupts = (result.interrupts ?? []).map(i => ({ id: i.id, name: i.name, reason: (i.reason ?? null) as JSONValue }));
    const status = statusOf(result.stopReason, interrupts.length > 0, budgetHit);
    // NOTE: for these stop reasons the last appended message is a Strands placeholder, not result.lastMessage.
    if (result.stopReason === 'contentFiltered') {
      added.splice(-1, 1, result.lastMessage);
    }
    if (status === 'failed') {
      added.pop();
      return await remember(outcome(status, result.stopReason, { error: { code: 'model_error' } }));
    }
    const snapshot = cleanSnapshot(agent.takeSnapshot({ preset: 'session', appData: { thread: request.ids.thread, agentVersion: request.ids.agentVersion, sdk: SDK_VERSION } }), budgetHit ? BUDGET_REFUSAL : undefined);
    const done = outcome(status, budgetHit ? 'budget' : result.stopReason, { snapshot, interrupts });
    if (status === 'cancelled') {
      done.newMessages = done.newMessages.filter(m => m !== result.lastMessage);
    }
    if (budgetHit) {
      done.newMessages.push(new Message({ role: 'assistant', content: [new TextBlock(LIMIT_REPLY)] }));
    }
    if (status === 'cancelled' && deadline.aborted && !signal.aborted) {
      done.error = { code: 'deadline' };
    }
    return await remember(done);
  } catch (error) {
    meter.closeFailedCall();
    // NOTE: Strands appends the cut-off reply before throwing; a failed run does not store it.
    if (error instanceof MaxTokensError) {
      const cut = added.findIndex(m => m.trackingId === error.partialMessage.trackingId);
      if (cut !== -1) {
        added.splice(cut, 1);
      }
    }
    deps.log.error({ run: request.ids.run, error }, 'turn failed');
    return await remember(outcome('failed', 'error', { error: { code: imageRefused(request, error) ? 'image_unsupported' : 'model_error' } }));
  } finally {
    await mcp.close();
  }
}
