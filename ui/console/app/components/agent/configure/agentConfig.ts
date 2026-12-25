import type { Timestamp } from '@bufbuild/protobuf/wkt';
import { timestampDate } from '@bufbuild/protobuf/wkt';
import { codePoints } from '#base/lib/format/text';

export interface FreeCondition {
  arg: string;
  values: string[];
  absent: boolean;
}

export interface CardField {
  label: string;
  path: string;
  kind: string;
  currency: string;
  currencyPath: string;
}

export interface CardLink {
  label: string;
  path: string;
  hosts: string[];
}

export interface CardConfig {
  layout: string;
  title: string;
  titlePath: string;
  rows: string;
  rowName: string;
  empty: string;
  fields: CardField[];
  actions: CardLink[];
}

export interface AgentToolConfig {
  name: string;
  requireApproval: boolean;
  freeWhen?: FreeCondition[];
  visitors?: boolean;
  labelRunning?: string;
  labelDone?: string;
  card?: CardConfig;
}

export interface AgentGrant {
  serverId: string;
  tools: AgentToolConfig[];
  missing: boolean;
}

export interface KnowledgeTuning {
  topK: number;
  minScore?: number;
  maxTokens: number;
}

export interface TranscriptionModel {
  providerId: string;
  model: string;
  providerMissing: boolean;
}

export interface WebToolsConfig {
  search: boolean;
  fetch: boolean;
  http: boolean;
  fetchAllowDomains: string[];
  httpHosts: string[];
  requestHeaders: string[];
  timeoutMs: number;
  maxCallsPerTurn: number;
}

export interface AgentConfig {
  identity: string;
  persona: string;
  instructions: string;
  providerId: string;
  model: string;
  helperModel: string;
  temperature: number;
  maxSteps: number;
  maxCostCents: number;
  grants: AgentGrant[];
  knowledgeSourceIds: string[];
  knowledgeSourcesMissing: number;
  knowledgeTuning: KnowledgeTuning;
  memoryStoreId: string;
  memoryStoreMissing: boolean;
  providerMissing: boolean;
  tools: AgentToolConfig[];
  transcriptionModel: TranscriptionModel;
  web: WebToolsConfig;
}

export interface AgentState {
  draft: AgentConfig;
  publishedVersion: number;
  draftUpdatedAt?: Date;
  unpublishedChanges: boolean;
}

export interface Change {
  key: string;
  params?: Record<string, string | number>;
}

interface WireTool {
  name: string;
  requireApproval: boolean;
  freeWhen?: { arg: string, values: string[], absent: boolean }[];
  visitors?: boolean;
  labelRunning?: string;
  labelDone?: string;
  card?: CardConfig;
}

export interface AgentLimits {
  maxSteps?: number;
  maxMaxSteps?: number;
  maxTemperature?: number;
  maxCostCents?: number;
  voiceNoteMaxSeconds?: number;
  voiceNoteMaxBytes?: number;
  webTimeoutMs?: number;
  maxWebTimeoutMs?: number;
  webMaxCallsPerTurn?: number;
  maxWebMaxCallsPerTurn?: number;
}

// limitsOf reads the server's agent defaults, leaving out a missing or 0 field so no bound or hint is shown for it.
export function limitsOf(d?: Required<AgentLimits>): AgentLimits {
  const set = (n?: number) => (n && n > 0 ? n : undefined);
  return { maxSteps: set(d?.maxSteps), maxMaxSteps: set(d?.maxMaxSteps), maxTemperature: set(d?.maxTemperature), maxCostCents: set(d?.maxCostCents), voiceNoteMaxSeconds: set(d?.voiceNoteMaxSeconds), voiceNoteMaxBytes: set(d?.voiceNoteMaxBytes), webTimeoutMs: set(d?.webTimeoutMs), maxWebTimeoutMs: set(d?.maxWebTimeoutMs), webMaxCallsPerTurn: set(d?.webMaxCallsPerTurn), maxWebMaxCallsPerTurn: set(d?.maxWebMaxCallsPerTurn) };
}

interface WireConfig {
  identity?: string;
  persona?: string;
  instructions: string;
  providerId: string;
  model: string;
  helperModel: string;
  temperature: number;
  maxSteps: number;
  maxCostCents: number;
  mcpServers: { serverId: string, tools: WireTool[], missing: boolean }[];
  knowledgeSourceIds?: string[];
  knowledgeSourcesMissing?: number;
  knowledgeTuning?: KnowledgeTuning;
  memoryStoreId?: string;
  memoryStoreMissing?: boolean;
  providerMissing: boolean;
  tools: WireTool[];
  transcriptionModel?: { providerId: string, model: string, providerMissing?: boolean };
  web?: WebToolsConfig;
}

export interface ChangeNames {
  provider: (id: string) => string;
  server: (id: string) => string;
  memoryStore?: (id: string) => string | undefined;
}

interface WireAgent {
  draft?: WireConfig;
  publishedVersion: number;
  draftUpdatedAt?: Timestamp;
  unpublishedChanges: boolean;
}

export type PromptField = 'identity' | 'persona' | 'instructions';

// promptLimits are the server's code point limits for each prompt field, in form order.
export const promptLimits: Record<PromptField, number> = { identity: 4000, persona: 4000, instructions: 32000 };

// promptTooLong returns the first prompt field over its limit, which the server would refuse.
export function promptTooLong(c: AgentConfig): PromptField | undefined {
  return (Object.keys(promptLimits) as PromptField[]).find(key => codePoints(c[key]) > promptLimits[key]);
}

// legacyPrompt is true when the whole prompt still sits in instructions, as in agents made before the split.
export function legacyPrompt(c: AgentConfig): boolean {
  return !!c.instructions.trim() && !c.identity.trim() && !c.persona.trim();
}

export function emptyConfig(): AgentConfig {
  return { identity: '', persona: '', instructions: '', providerId: '', model: '', helperModel: '', temperature: 0, maxSteps: 0, maxCostCents: 0, grants: [], knowledgeSourceIds: [], knowledgeSourcesMissing: 0, knowledgeTuning: { topK: 0, maxTokens: 0 }, memoryStoreId: '', memoryStoreMissing: false, providerMissing: false, tools: [], transcriptionModel: { providerId: '', model: '', providerMissing: false }, web: webOf() };
}

// webOf copies the web tools, reading a config saved before they existed as all off.
function webOf(w?: WebToolsConfig): WebToolsConfig {
  return {
    search: w?.search ?? false,
    fetch: w?.fetch ?? false,
    http: w?.http ?? false,
    fetchAllowDomains: [...(w?.fetchAllowDomains ?? [])],
    httpHosts: [...(w?.httpHosts ?? [])],
    requestHeaders: [...(w?.requestHeaders ?? [])],
    timeoutMs: w?.timeoutMs ?? 0,
    maxCallsPerTurn: w?.maxCallsPerTurn ?? 0,
  };
}

export function fromWire(c?: WireConfig): AgentConfig {
  if (!c) {
    return emptyConfig();
  }
  const tool = (t: WireTool): AgentToolConfig => ({ name: t.name, requireApproval: t.requireApproval, freeWhen: t.freeWhen?.map(f => ({ arg: f.arg, values: [...f.values], absent: f.absent })) ?? [], visitors: t.visitors || undefined, labelRunning: t.labelRunning || undefined, labelDone: t.labelDone || undefined, ...(t.card ? { card: cardOf(t.card) } : {}) });
  return {
    identity: c.identity ?? '',
    persona: c.persona ?? '',
    instructions: c.instructions,
    providerId: c.providerId,
    model: c.model,
    helperModel: c.helperModel,
    temperature: c.temperature,
    maxSteps: c.maxSteps,
    maxCostCents: c.maxCostCents,
    grants: c.mcpServers.map(g => ({ serverId: g.serverId, tools: g.tools.map(tool), missing: g.missing })),
    knowledgeSourceIds: [...(c.knowledgeSourceIds ?? [])],
    knowledgeSourcesMissing: c.knowledgeSourcesMissing ?? 0,
    knowledgeTuning: tuningOf(c.knowledgeTuning),
    memoryStoreId: c.memoryStoreId ?? '',
    memoryStoreMissing: c.memoryStoreMissing ?? false,
    providerMissing: c.providerMissing,
    tools: c.tools.map(tool),
    transcriptionModel: { providerId: c.transcriptionModel?.providerId ?? '', model: c.transcriptionModel?.model ?? '', providerMissing: c.transcriptionModel?.providerMissing ?? false },
    web: webOf(c.web),
  };
}

// toWire is the draft as UpdateAgentDraft takes it: never the legacy tools, the output-only flags or a grant whose server is gone.
export function toWire(c: AgentConfig) {
  return {
    identity: c.identity,
    persona: c.persona,
    instructions: c.instructions,
    providerId: c.providerId,
    model: c.model,
    helperModel: c.helperModel,
    temperature: c.temperature,
    maxSteps: c.maxSteps,
    maxCostCents: c.maxCostCents,
    mcpServers: c.grants.filter(g => !g.missing).map(g => ({ serverId: g.serverId, tools: g.tools.map(t => ({ name: t.name, requireApproval: t.requireApproval, freeWhen: t.requireApproval ? (t.freeWhen ?? []) : [], visitors: (!t.requireApproval && t.visitors) || undefined, labelRunning: t.labelRunning, labelDone: t.labelDone, ...(t.card ? { card: cardOf(t.card) } : {}) })) })),
    knowledgeSourceIds: [...c.knowledgeSourceIds],
    knowledgeTuning: tuningOf(c.knowledgeTuning),
    memoryStoreId: c.memoryStoreId,
    web: webOf(c.web),
    ...(c.transcriptionModel.providerId && !c.transcriptionModel.providerMissing ? { transcriptionModel: { providerId: c.transcriptionModel.providerId, model: c.transcriptionModel.model } } : {}),
  };
}

// cardOf copies a card field by field, which drops what the decoded message carries beside its values.
export function cardOf(c: CardConfig): CardConfig {
  return {
    layout: c.layout,
    title: c.title,
    titlePath: c.titlePath,
    rows: c.rows,
    rowName: c.rowName,
    empty: c.empty,
    fields: c.fields.map(f => ({ label: f.label, path: f.path, kind: f.kind, currency: f.currency, currencyPath: f.currencyPath })),
    actions: c.actions.map(a => ({ label: a.label, path: a.path, hosts: [...a.hosts] })),
  };
}

// tuningOf copies a tuning, leaving an unset minimum relevance unset so the recommended value applies.
function tuningOf(t?: KnowledgeTuning): KnowledgeTuning {
  return { topK: t?.topK ?? 0, maxTokens: t?.maxTokens ?? 0, ...(t?.minScore === undefined ? {} : { minScore: t.minScore }) };
}

function grantedTools(c: AgentConfig, names: ChangeNames) {
  return new Map(c.grants.filter(g => !g.missing).flatMap(g => g.tools.map(t => [`${names.server(g.serverId)}__${t.name}`, t] as const)));
}

export function stateOf(a: WireAgent): AgentState {
  return {
    draft: fromWire(a.draft),
    publishedVersion: a.publishedVersion,
    draftUpdatedAt: a.draftUpdatedAt ? timestampDate(a.draftUpdatedAt) : undefined,
    unpublishedChanges: a.unpublishedChanges,
  };
}

// changes lists what publishing the draft changes against the live config, as locale keys under configure.change_*.
export function changes(draft: AgentConfig, live: AgentConfig | undefined, money: (cents: number) => string, names: ChangeNames): Change[] {
  if (!live) {
    return [{ key: 'configure.change_first' }];
  }
  const out: Change[] = [];
  if (draft.identity !== live.identity) {
    out.push({ key: 'configure.change_identity' });
  }
  if (draft.persona !== live.persona) {
    out.push({ key: 'configure.change_persona' });
  }
  if (draft.instructions !== live.instructions) {
    out.push({ key: 'configure.change_instructions' });
  }
  if (draft.providerId !== live.providerId || draft.model !== live.model) {
    out.push({ key: 'configure.change_provider_model', params: { provider: draft.providerId ? names.provider(draft.providerId) : '—', model: draft.model || '—' } });
  }
  if (draft.helperModel !== live.helperModel) {
    out.push(draft.helperModel ? { key: 'configure.change_helper', params: { model: draft.helperModel } } : { key: 'configure.change_helper_same' });
  }
  if (draft.temperature !== live.temperature) {
    out.push({ key: 'configure.change_temperature', params: { from: live.temperature, to: draft.temperature } });
  }
  if (draft.maxSteps !== live.maxSteps) {
    out.push({ key: 'configure.change_max_steps', params: { from: live.maxSteps, to: draft.maxSteps } });
  }
  if (draft.maxCostCents !== live.maxCostCents) {
    out.push({ key: 'configure.change_budget', params: { from: money(live.maxCostCents), to: money(draft.maxCostCents) } });
  }
  const before = grantedTools(live, names);
  const after = grantedTools(draft, names);
  for (const [name, tool] of after) {
    const old = before.get(name);
    if (!old) {
      out.push({ key: tool.requireApproval ? 'configure.change_tool_added_approval' : 'configure.change_tool_added', params: { tool: name } });
    } else if (old.requireApproval !== tool.requireApproval) {
      out.push({ key: tool.requireApproval ? 'configure.change_tool_needs_approval' : 'configure.change_tool_no_approval', params: { tool: name } });
    } else if (tool.requireApproval && JSON.stringify(old.freeWhen ?? []) !== JSON.stringify(tool.freeWhen ?? [])) {
      out.push({ key: 'configure.change_tool_rule', params: { tool: name } });
    }
    if (old && !!old.visitors !== !!tool.visitors) {
      out.push({ key: tool.visitors ? 'configure.change_tool_visitors_on' : 'configure.change_tool_visitors_off', params: { tool: name } });
    }
    if (old && ((old.labelRunning ?? '') !== (tool.labelRunning ?? '') || (old.labelDone ?? '') !== (tool.labelDone ?? ''))) {
      out.push({ key: 'configure.change_tool_labels', params: { tool: name } });
    }
    if (old && JSON.stringify(old.card) !== JSON.stringify(tool.card)) {
      out.push({ key: tool.card ? 'configure.change_tool_card' : 'configure.change_tool_card_removed', params: { tool: name } });
    }
  }
  for (const name of before.keys()) {
    if (!after.has(name)) {
      out.push({ key: 'configure.change_tool_removed', params: { tool: name } });
    }
  }
  if ([...draft.knowledgeSourceIds].sort().join() !== [...live.knowledgeSourceIds].sort().join()) {
    out.push({ key: 'configure.change_knowledge' });
  }
  if (JSON.stringify(tuningOf(draft.knowledgeTuning)) !== JSON.stringify(tuningOf(live.knowledgeTuning))) {
    out.push({ key: 'configure.change_knowledge_tuning' });
  }
  if (draft.memoryStoreId !== live.memoryStoreId) {
    const from = names.memoryStore?.(live.memoryStoreId);
    const to = names.memoryStore?.(draft.memoryStoreId);
    if (!live.memoryStoreId) {
      out.push({ key: 'configure.change_memory_on' });
    } else if (!draft.memoryStoreId) {
      out.push({ key: 'configure.change_memory_off' });
    } else {
      out.push(from && to ? { key: 'configure.change_memory_store_named', params: { from, to } } : { key: 'configure.change_memory_store' });
    }
  }
  const sttFrom = live.transcriptionModel;
  const sttTo = draft.transcriptionModel;
  if (sttTo.providerId !== sttFrom.providerId || sttTo.model !== sttFrom.model) {
    const named = (tm: TranscriptionModel) => `${tm.model} · ${names.provider(tm.providerId)}`;
    if (!sttTo.providerId) {
      out.push({ key: 'configure.change_transcription_off' });
    } else if (!sttFrom.providerId) {
      out.push({ key: 'configure.change_transcription_on', params: { model: named(sttTo) } });
    } else {
      out.push({ key: 'configure.change_transcription_changed', params: { from: named(sttFrom), to: named(sttTo) } });
    }
  }
  const webTools = [['search', 'web_search'], ['fetch', 'web_fetch'], ['http', 'http_request']] as const;
  for (const [field, tool] of webTools) {
    if (draft.web[field] !== live.web[field]) {
      out.push({ key: draft.web[field] ? 'configure.change_web_on' : 'configure.change_web_off', params: { tool } });
    }
  }
  const lists = (w: WebToolsConfig) => JSON.stringify([w.fetchAllowDomains, w.httpHosts, w.requestHeaders]);
  if (lists(draft.web) !== lists(live.web)) {
    out.push({ key: 'configure.change_web_lists' });
  }
  if (draft.web.timeoutMs !== live.web.timeoutMs || draft.web.maxCallsPerTurn !== live.web.maxCallsPerTurn) {
    out.push({ key: 'configure.change_web_limits' });
  }
  return out;
}
