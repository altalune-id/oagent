export interface HeroMockCopy {
  prompt: string;
  send: string;
  agent: { name: string, knowledge: string, tool: string, needsApproval: string, maxCost: string, maxCostValue: string };
  apiPath: string;
  approved: string;
  publish: string;
  version: string;
  live: string;
  tabs: { whatsapp: string, app: string, try: string };
  tabsLabel: string;
  appBadge: string;
  testBadge: string;
  ask: string;
  answer: string;
  alt: string;
}

export interface KnowledgeMockCopy {
  alt: string;
  title: string;
  sources: { name: string, kind: 'url' | 'pdf' | 'docx' | 'text' }[];
  reading: string;
  ready: string;
}

export interface ApprovalMockCopy {
  alt: string;
  preview: string;
  tool: string;
  askEvery: string;
  replyPrompt: string;
  reply: string;
  approved: string;
}

export interface SpendCapCopy {
  alt: string;
  label: string;
  amount: string;
  limitReached: string;
}

export interface ChannelsMockCopy {
  alt: string;
  voiceNote: string;
  photo: string;
  site: string;
  app: string;
  sdk: string;
  key: string;
  agentId: string;
}

export interface ConsoleMockCopy {
  conversations: { title: string, customer: string, step: string, agent: string, thanks: string };
  memory: { title: string, person: string, facts: string[], saved: string };
  tools: { title: string, needsApproval: string, items: { name: string, kind: string, on: boolean, approval?: boolean }[] };
  model: { title: string, providers: { name: string, model: string }[], keyLabel: string, keyValue: string, keySet: string };
}

export type ConsoleVariant = 'conversations' | 'memory' | 'tools' | 'model';

export interface Titled {
  title: string;
  body: string;
}

export interface SiteCopy {
  meta: { title: string, description: string, ogTitle: string, ogDescription: string };
  nav: {
    links: { label: string, href: string }[],
    cta: string,
    themeLabel: string,
    pauseLabel: string,
    playLabel: string,
    languageLabel: string,
    githubLabel: string,
    menuLabel: string,
    skipLabel: string,
    localeLabel: string,
  };
  setup: {
    eyebrow: string,
    title: string,
    line: string,
    optional: string,
    labels: { identity: string, persona: string, instructions: string, tryIt: string, draft: string, v1: string, v2: string },
    agentName: string,
    identity: string,
    personaBefore: string,
    personaAfter: string,
    instructions: string[],
    customer: string,
    replyBefore: string,
    replyAfter: string,
    versions: string[],
    publish: string,
    alt: string,
  };
  hero: { eyebrow: string, prefix: string, phrases: string[], sub: string, primaryCta: string, secondaryCta: string };
  plugIn: {
    eyebrow: string,
    title: string,
    line: string,
    ask: string,
    names: string[],
    setup: {
      groupLabel: string,
      chat: { tab: string, body: string, copy: string, success: string, idle: string },
      coding: { tab: string, body: string, copy: string, success: string },
    },
    steps: { title: string, body: string, typed: string }[],
  };
  knowledge: { eyebrow: string, title: string, body: string };
  control: { eyebrow: string, title: string, approvals: Titled, spend: Titled };
  channels: { eyebrow: string, title: string, body: string, risk: string };
  console: { eyebrow: string, title: string, cards: (Titled & { variant: ConsoleVariant })[] };
  openSource: {
    eyebrow: string,
    title: string,
    cloud: { title: string, body: string, points: string[], cta: string },
    selfHost: { title: string, body: string, options: { name: string, detail: string, href: string }[], stack: string, cta: string },
  };
  pricing: { body: string, note: string };
  faq: { eyebrow: string, title: string, items: { q: string, a: string }[] };
  finalCta: { title: string, cta: string, github: string };
  copyBar: { value: string, copied: string, manual: string };
  footer: {
    tagline: string,
    columnTitles: { apps: string, legal: string, resources: string },
    terms: string,
    privacy: string,
    github: string,
    copyright: string,
    trademarks: string,
  };
  mocks: {
    steps: { signIn: string, ask: string },
    hero: HeroMockCopy,
    knowledge: KnowledgeMockCopy,
    approval: ApprovalMockCopy,
    spend: SpendCapCopy,
    channels: ChannelsMockCopy,
    console: ConsoleMockCopy,
  };
}
