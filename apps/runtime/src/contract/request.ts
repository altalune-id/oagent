import { MessageSchema, UserMessageSchema } from '@ag-ui/core/schemas';
import { z } from 'zod';

import { RESERVED_HEADERS, SEARCH_KINDS, validHost } from './web.ts';

export const CONTRACT_VERSION = 3;
export const IMAGE_CONTRACT_VERSION = 2;
export const APPROVAL_CONTRACT_VERSION = 3;
export const MAX_PASSAGES = 10;
export const MAX_PASSAGE_CHARS = 20_000;
export const MAX_MEMORY_FACTS = 5;
export const MAX_FACT_RUNES = 500;

export const ModelProvider = {
  OPENAI_COMPATIBLE: 'openai_compatible',
  ANTHROPIC: 'anthropic',
} as const;

export const MCPAuthKind = {
  NONE: 'none',
  BEARER: 'bearer',
  HEADER: 'header',
} as const;

export const MemoryExtract = {
  FACTS: 'facts',
  USER_TEXTS: 'userTexts',
  NONE: 'none',
} as const;

export const ToolResultStatus = {
  SUCCESS: 'success',
  ERROR: 'error',
} as const;

const ms = z.number().int().positive();
const micros = z.number().int().nonnegative();

const ModelSpec = z.strictObject({
  provider: z.enum(ModelProvider).default(ModelProvider.OPENAI_COMPATIBLE),
  baseUrl: z.string().min(1),
  apiKey: z.string().min(1),
  modelId: z.string().min(1),
  maxTokens: z.number().int().positive().optional(),
});

const MCPAuth = z.strictObject({
  kind: z.enum(MCPAuthKind),
  header: z.string().min(1).optional(),
  value: z.string().min(1).optional(),
});

const FreeCondition = z.strictObject({
  arg: z.string().regex(/^[A-Z_]\w{0,63}$/i),
  values: z.array(z.unknown()).max(16),
  absent: z.boolean().optional(),
});

export const ApprovalSpecSchema = z.discriminatedUnion('mode', [
  z.strictObject({ mode: z.literal('never') }),
  z.strictObject({ mode: z.literal('always') }),
  z.strictObject({ mode: z.literal('conditional'), freeWhen: z.array(FreeCondition).min(1).max(8) }),
]);

export type ApprovalSpec = z.infer<typeof ApprovalSpecSchema>;

const MCPServerSpec = z.strictObject({
  name: z.string().min(1),
  url: z.string().min(1),
  auth: MCPAuth,
  allowedTools: z.array(z.string().min(1)).optional(),
  tools: z.array(z.strictObject({ name: z.string().min(1), approval: ApprovalSpecSchema })).optional(),
  connectTimeoutMs: ms,
  callTimeoutMs: ms,
});

const ToolResult = z.strictObject({
  status: z.enum(ToolResultStatus),
  content: z.array(z.record(z.string(), z.unknown())),
});

const TurnInput = z.discriminatedUnion('kind', [
  z.strictObject({ kind: z.literal('message'), message: UserMessageSchema }),
  z.strictObject({
    kind: z.literal('resume'),
    responses: z.array(z.strictObject({ interruptId: z.string().min(1), response: z.unknown() })).min(1),
  }),
  z.strictObject({ kind: z.literal('continue') }),
]);

const Prices = z.strictObject({ input: micros, output: micros, cacheRead: micros, cacheWrite: micros });

const Budget = z.strictObject({
  remainingMicros: z.number().int(),
  prices: Prices,
  helperPrices: Prices.optional(),
  webSearchPrice: micros.optional(),
});

const host = z.string().refine(validHost);
const headerName = z.string().regex(/^[\w!#$%&'*+.^`|~-]{1,64}$/);

const WebSpec = z.strictObject({
  timeoutMs: z.number().int().min(1000).max(30_000),
  maxCallsPerTurn: z.number().int().min(1).max(50),
  search: z.strictObject({ kind: z.enum(SEARCH_KINDS), apiKey: z.string().min(1) }).optional(),
  fetch: z.strictObject({ allowDomains: z.array(host).max(50) }).optional(),
  http: z.strictObject({
    hosts: z.array(host).min(1).max(50),
    requestHeaders: z.array(headerName).max(20),
    secrets: z.array(z.strictObject({
      host,
      header: headerName.refine(h => !RESERVED_HEADERS.has(h.toLowerCase())),
      value: z.string().min(1),
    })).max(50),
  }).optional(),
});

const KnowledgePassageSchema = z.strictObject({
  text: z.string().min(1).max(MAX_PASSAGE_CHARS),
  title: z.string().min(1).max(500),
  heading: z.string().max(500).optional(),
  page: z.number().int().positive().optional(),
  url: z.string().max(2048).optional(),
});

export type KnowledgePassage = z.infer<typeof KnowledgePassageSchema>;

const MemoryFactSchema = z.strictObject({
  text: z.string().refine(t => t.trim() !== '' && [...t].length <= MAX_FACT_RUNES),
  createdAt: z.iso.datetime({ offset: true }),
});

export type MemoryFact = z.infer<typeof MemoryFactSchema>;

const TurnRequestShape = z.strictObject({
  contractVersion: z.union([z.literal(1), z.literal(IMAGE_CONTRACT_VERSION), z.literal(APPROVAL_CONTRACT_VERSION)]),
  ids: z.strictObject({
    run: z.string().min(1),
    thread: z.string().min(1),
    agent: z.string().min(1),
    agentVersion: z.number().int().nonnegative(),
    attempt: z.number().int().positive(),
    project: z.string().min(1),
  }),
  agent: z.strictObject({
    instructions: z.string(),
    temperature: z.number().min(0).max(2),
    maxSteps: z.number().int().nonnegative(),
    model: ModelSpec,
    helperModel: ModelSpec.optional(),
  }),
  mcpServers: z.array(MCPServerSpec),
  snapshot: z.record(z.string(), z.unknown()).nullable(),
  history: z.array(MessageSchema),
  input: TurnInput,
  storedResults: z.array(z.strictObject({ toolUseId: z.string().min(1), result: ToolResult })),
  limits: z.strictObject({ deadlineMs: ms, budget: Budget.nullable() }),
  knowledge: z.array(KnowledgePassageSchema).max(MAX_PASSAGES).optional(),
  memory: z.strictObject({ facts: z.array(MemoryFactSchema).max(MAX_MEMORY_FACTS), extract: z.enum(MemoryExtract) }).optional(),
  guardrails: z.strictObject({ keyPrefix: z.string().regex(/^[\w-]{1,32}$/).optional() }).optional(),
  web: WebSpec.optional(),
  summarize: z.boolean().optional(),
});

function isJsonObjectText(text: string): boolean {
  if (text === '') {
    return true;
  }
  try {
    const v: unknown = JSON.parse(text);
    return v !== null && typeof v === 'object' && !Array.isArray(v);
  } catch {
    return false;
  }
}

export const TurnRequestSchema = TurnRequestShape.superRefine((req, ctx) => {
  req.mcpServers.forEach((server, i) => {
    const v3 = req.contractVersion >= APPROVAL_CONTRACT_VERSION;
    if (v3 ? server.tools === undefined || server.allowedTools !== undefined : server.allowedTools === undefined || server.tools !== undefined) {
      ctx.addIssue({ code: 'custom', path: ['mcpServers', i], message: v3 ? 'v3 takes tools with approval specs' : 'v1 and v2 take allowedTools' });
    }
  });
  if (req.agent.helperModel && req.limits.budget && !req.limits.budget.helperPrices) {
    ctx.addIssue({ code: 'custom', path: ['limits', 'budget', 'helperPrices'], message: 'a helper model under a budget needs its prices' });
  }
  if (req.web && !req.web.search && !req.web.fetch && !req.web.http) {
    ctx.addIssue({ code: 'custom', path: ['web'], message: 'web needs at least one tool' });
  }
  req.web?.http?.secrets.forEach((secret, i) => {
    if (!req.web!.http!.hosts.includes(secret.host)) {
      ctx.addIssue({ code: 'custom', path: ['web', 'http', 'secrets', i, 'host'], message: 'a secret host must be an http host' });
    }
  });
  if (req.web?.search && req.limits.budget && req.limits.budget.webSearchPrice === undefined) {
    ctx.addIssue({ code: 'custom', path: ['limits', 'budget', 'webSearchPrice'], message: 'web search under a budget needs its price' });
  }
  if (req.memory && req.input.kind !== 'message') {
    ctx.addIssue({ code: 'custom', path: ['memory'], message: 'memory only on a message leg' });
  }
  if (req.input.kind === 'resume' && req.snapshot === null) {
    ctx.addIssue({ code: 'custom', path: ['snapshot'], message: 'resume needs the snapshot it resumes' });
  }
  if (req.input.kind === 'continue' && (req.snapshot !== null || req.history.at(-1)?.role !== 'tool')) {
    ctx.addIssue({ code: 'custom', path: ['input', 'kind'], message: 'continue needs no snapshot and a history ending in a tool result' });
  }
  req.history.forEach((m, i) => {
    if (m.role !== 'assistant') {
      return;
    }
    (m.toolCalls ?? []).forEach((call, j) => {
      if (!isJsonObjectText(call.function.arguments)) {
        ctx.addIssue({ code: 'custom', path: ['history', i, 'toolCalls', j, 'function', 'arguments'], message: 'not a JSON object' });
      }
    });
  });
});

export type TurnRequest = z.infer<typeof TurnRequestSchema>;

export type Validation = { ok: true, request: TurnRequest } | { ok: false, fields: string[] };

export function validateRequest(raw: unknown): Validation {
  const parsed = TurnRequestSchema.safeParse(raw);
  if (parsed.success) {
    return { ok: true, request: parsed.data };
  }
  const fields = new Set<string>();
  for (const issue of parsed.error.issues) {
    const base = issue.path.map(String);
    if (issue.code === 'unrecognized_keys') {
      for (const key of issue.keys) {
        fields.add([...base, key].join('.'));
      }
      continue;
    }
    fields.add(base.join('.'));
  }
  return { ok: false, fields: [...fields] };
}
