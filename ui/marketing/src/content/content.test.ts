import { describe, expect, it } from 'vite-plus/test';
import { copy } from '.';
import { site } from '../site';

const stepMocks = {
  en: { signIn: 'Continue with Altalune', ask: 'Build a support agent for my shop and publish it.' },
  id: { signIn: 'Continue with Altalune', ask: 'Buatkan agen layanan pelanggan untuk toko saya, lalu terbitkan.' },
};

const ctas = {
  en: { nav: 'Get started', primary: 'Build your first agent', secondary: 'Add to your AI', github: 'View on GitHub', copy: 'Copy prompt', copied: 'Copied ✓' },
  id: { nav: 'Mulai', primary: 'Buat agen pertama Anda', secondary: 'Tambahkan ke AI Anda', github: 'Lihat di GitHub', copy: 'Salin prompt', copied: 'Tersalin ✓' },
};

const consoleLabels = {
  en: { needsApproval: 'Ask every time', maxCost: 'Max cost per run', publish: 'Publish', tryIt: 'Try it', knowledge: 'Knowledge', approved: 'Approved', limitReached: 'Limit reached', reading: 'Reading', ready: 'Ready', replyPrompt: 'Reply YES or NO' },
  id: { needsApproval: 'Selalu tanya', maxCost: 'Biaya maksimal per run', publish: 'Publikasikan', tryIt: 'Coba', knowledge: 'Pengetahuan', approved: 'Disetujui', limitReached: 'Batas tercapai', reading: 'Membaca', ready: 'Siap', replyPrompt: 'Balas YA atau TIDAK' },
};

const spend = {
  en: { alt: 'The agent stops when its cost limit is reached', amount: '$0.50 / $0.50' },
  id: { alt: 'Agen berhenti saat batas biayanya tercapai', amount: '$0.50 / $0.50' },
};

const tabs = {
  en: ['WhatsApp', 'Your app', 'Try it'],
  id: ['WhatsApp', 'Aplikasi', 'Coba'],
};

const replaced = {
  en: {
    channels: 'Link your WhatsApp number through GOpenWA, or add a chat to your website with one snippet of code. Developers can call the same agent from their own app, through our API or an OpenAI SDK.',
    faq5: 'No. OAgent connects through GOpenWA, an unofficial client, and WhatsApp can ban a linked number.',
    heroAlt: 'A prompt builds a shop support agent and publishes it to WhatsApp and, through the API, your app',
    banRisk: ['unofficial', 'ban'],
  },
  id: {
    channels: 'Tautkan nomor WhatsApp Anda lewat GOpenWA, atau pasang chat di situs Anda dengan satu potongan kode. Developer bisa memanggil agen yang sama dari aplikasi mereka, lewat API kami atau SDK OpenAI.',
    faq5: 'Tidak. OAgent terhubung lewat GOpenWA, klien tidak resmi, dan WhatsApp bisa memblokir nomor yang ditautkan.',
    heroAlt: 'Sebuah perintah membuat agen toko lalu menerbitkannya ke WhatsApp dan, lewat API, ke aplikasi Anda',
    banRisk: ['tidak resmi', 'memblokir'],
  },
};

function strings(value: unknown, path = ''): [string, string][] {
  if (typeof value === 'string') {
    return [[path, value]];
  }
  if (Array.isArray(value)) {
    return value.flatMap((item, i) => strings(item, `${path}[${i}]`));
  }
  if (value && typeof value === 'object') {
    return Object.entries(value).flatMap(([key, item]) => strings(item, path ? `${path}.${key}` : key));
  }
  return [];
}

const aiAllowed = [/^plugIn\.names\[/, /^footer\.trademarks$/];

const review = {
  en: {
    sub: 'Your agent answers customers on WhatsApp and your website, using your own pages and files. Refunds and other actions you choose wait for approval.',
    spendTitle: 'A cost limit on every reply.',
    spendBody: 'Set a max cost per run, which is one customer message and the agent\'s reply. The agent stops when it reaches the limit, though one model call can run slightly over.',
    approvals: 'Set actions like a refund to "Ask every time". The agent shows exactly what it will do, then waits. Approve it in the console or reply YES on WhatsApp.',
    knowledge: 'Add your website or upload PDFs, Word files and notes. The agent searches them before it answers. Chat with it in Try it before any customer sees it.',
    mistakes: 'Yes, like any AI. Test it in Try it before you publish, tell it in Instructions to say "I don\'t know" instead of guessing, read its conversations, and require approval for actions that matter.',
    apps: 'Any AI app or coding tool that supports MCP servers with OAuth sign-in. Some need a paid plan for this.',
    tagline: 'OAgent lets you build an AI agent in plain words, teach it your business, and put it on WhatsApp or your website. You choose which actions wait for approval.',
    pricingNote: 'Each agent has a max cost per run, so one chat can\'t run up your bill.',
  },
  id: {
    sub: 'Agen Anda menjawab pelanggan di WhatsApp dan di situs Anda, berdasarkan halaman dan file Anda. Refund dan tindakan lain yang Anda pilih menunggu persetujuan.',
    spendTitle: 'Batas biaya untuk setiap balasan.',
    spendBody: 'Atur biaya maksimal per run, yaitu satu pesan pelanggan dan balasan agen. Agen berhenti saat batas tercapai, walau satu panggilan model bisa sedikit melewatinya.',
    approvals: 'Atur tindakan seperti refund ke "Selalu tanya". Agen menunjukkan persis apa yang akan dilakukan, lalu menunggu. Setujui di konsol atau balas YA di WhatsApp.',
    knowledge: 'Tambahkan situs Anda atau unggah PDF, file Word, dan catatan. Agen mencarinya sebelum menjawab. Coba ngobrol dengannya di Coba sebelum pelanggan melihatnya.',
    mistakes: 'Bisa, seperti AI mana pun. Uji di Coba sebelum terbit, tulis di Instruksi agar ia bilang "tidak tahu" daripada menebak, baca percakapannya, dan wajibkan persetujuan untuk tindakan penting.',
    apps: 'Aplikasi AI atau alat coding apa pun yang mendukung server MCP dengan masuk OAuth. Sebagian perlu paket berbayar untuk ini.',
    tagline: 'OAgent membantu Anda membuat agen AI dengan bahasa sehari‑hari, mengajarinya bisnis Anda, dan memasangnya di WhatsApp atau situs Anda. Anda yang memilih tindakan mana yang menunggu persetujuan.',
    pricingNote: 'Setiap agen punya biaya maksimal per run, jadi satu percakapan tidak bisa membengkakkan tagihan.',
  },
};

const setupLabels = {
  en: { identity: 'Who you are', persona: 'Persona and style', instructions: 'Instructions', tryIt: 'Try it', draft: 'Draft', v1: 'v1', v2: 'v2' },
  id: { identity: 'Identitas agen', persona: 'Persona dan gaya', instructions: 'Instruksi', tryIt: 'Coba', draft: 'Draf', v1: 'v1', v2: 'v2' },
};

const navLabels = {
  en: ['Setup', 'Control', 'Channels', 'Console', 'Open source', 'FAQ'],
  id: ['Atur', 'Kendali', 'Saluran', 'Konsol', 'Open source', 'FAQ'],
};

const setupVersions = {
  en: ['v1 live', 'v1 live · unpublished changes', 'v2 live'],
  id: ['v1 aktif', 'v1 aktif · ada perubahan belum terbit', 'v2 aktif'],
};

const prompts = {
  en: `Connect to OAgent at ${site.mcpUrl}, sign me in, then build a support agent for my shop.`,
  id: `Hubungkan ke OAgent di ${site.mcpUrl}, bantu saya masuk, lalu buat agen layanan untuk toko saya.`,
};

const setupSwitch = {
  en: {
    tabs: { chat: 'Chat app', coding: 'Coding tool' },
    copyLink: 'Copy link',
    chatBody: 'In your AI\'s settings, open Connectors, add a custom connector and paste the link.',
    codingBody: 'Paste the prompt into your coding tool\'s chat. It adds OAgent and opens sign-in in your browser.',
    chatSuccess: 'Now paste it in Connectors.',
    codingSuccess: 'Now paste it in your coding tool.',
    chatIdle: 'Some apps call this Apps. It may need a paid plan.',
  },
  id: {
    tabs: { chat: 'Aplikasi chat', coding: 'Coding tool' },
    copyLink: 'Salin tautan',
    chatBody: 'Di pengaturan asisten AI Anda, buka Konektor, tambahkan konektor kustom, lalu tempel tautannya.',
    codingBody: 'Tempel prompt ini di chat coding tool Anda. OAgent langsung ditambahkan dan halaman masuk terbuka di browser.',
    chatSuccess: 'Sekarang tempel di Konektor.',
    codingSuccess: 'Sekarang tempel di coding tool Anda.',
    chatIdle: 'Di beberapa aplikasi menu ini bernama Apps. Mungkin perlu paket berbayar.',
  },
};

const openSource = {
  en: { title: 'Open source (Apache\u20112.0). Use our cloud, or host it yourself.', github: 'View on GitHub', binary: 'Single binary' },
  id: { title: 'Open source (Apache\u20112.0). Pakai cloud kami, atau pasang sendiri.', github: 'Lihat di GitHub', binary: 'Satu binary' },
};

const ai = {
  en: {
    title: 'Run OAgent by chatting with your AI.',
    line: 'Describe the support agent you want. Your AI builds and publishes it.',
    ask: 'Just ask',
    names: ['ChatGPT', 'Claude', 'your AI'],
    trust: 'You sign in; your password never goes to the AI.',
  },
  id: {
    title: 'Kelola OAgent cukup dengan chat ke asisten AI Anda.',
    line: 'Ceritakan agen layanan yang Anda mau. Asisten AI Anda yang membuat dan menerbitkannya.',
    ask: 'Cukup minta ke',
    names: ['ChatGPT', 'Claude', 'asisten AI Anda'],
    trust: 'Anda masuk sendiri; kata sandi tidak pernah diberikan ke AI.',
  },
};

const apps = { en: 'Shop catalog app', id: 'Aplikasi katalog toko' };

const toolsBody = {
  en: 'Web search, the APIs you allow, and apps you connect.',
  id: 'Pencarian web, API yang Anda izinkan, dan aplikasi yang Anda hubungkan.',
};

const consoleTitles = {
  en: { conversations: 'Conversations', memory: 'Memories', tools: 'Tools', model: 'Model providers', keyLabel: 'API key', keySet: 'Key set' },
  id: { conversations: 'Percakapan', memory: 'Memori', tools: 'Alat', model: 'Penyedia model', keyLabel: 'Kunci API', keySet: 'Kunci tersimpan' },
};

describe.each(['en', 'id'] as const)('copy %s', (locale) => {
  const c = copy[locale];
  const all = strings(c);

  it('fits the head limits', () => {
    expect(c.meta.title.length).toBeLessThanOrEqual(60);
    expect(c.meta.description.length).toBeLessThanOrEqual(155);
  });

  it('has 5 phrases, 8 FAQ items and 4 console cards', () => {
    expect(c.hero.phrases).toHaveLength(5);
    expect(c.faq.items).toHaveLength(8);
    expect(c.console.cards.map(card => card.variant)).toEqual(['conversations', 'memory', 'tools', 'model']);
  });

  it('uses the pm CTA labels', () => {
    expect(c.hero.primaryCta).toBe(ctas[locale].primary);
    expect(c.nav.cta).toBe(ctas[locale].nav);
    expect(c.openSource.cloud.cta).toBe(ctas[locale].nav);
    expect(c.finalCta.cta).toBe(ctas[locale].primary);
    expect(c.finalCta.github).toBe(ctas[locale].github);
    expect(c.hero.secondaryCta).toBe(ctas[locale].secondary);
    expect(c.plugIn.setup.coding.copy).toBe(ctas[locale].copy);
    expect(c.copyBar.copied).toBe(ctas[locale].copied);
    expect(c.copyBar.manual).toBe(locale === 'en' ? 'Press Ctrl/⌘+C to copy' : 'Tekan Ctrl/⌘+C untuk menyalin');
  });

  it('puts a ready prompt in the copy button and no typed demo in step 1', () => {
    expect(c.copyBar.value).toBe(prompts[locale]);
    expect(c.copyBar.value).toContain(site.mcpUrl);
    expect(Object.keys(c.copyBar).sort()).toEqual(['copied', 'manual', 'value']);
    const { chat, coding } = c.plugIn.setup;
    const s = setupSwitch[locale];
    expect([chat.tab, coding.tab]).toEqual([s.tabs.chat, s.tabs.coding]);
    expect(chat).toMatchObject({ body: s.chatBody, copy: s.copyLink, success: s.chatSuccess, idle: s.chatIdle });
    expect(coding).toMatchObject({ body: s.codingBody, success: s.codingSuccess });
    expect(c.plugIn.setup.groupLabel.length).toBeGreaterThan(0);
    expect(c.plugIn.steps.map(st => st.typed)).toEqual(['', '', '']);
    expect(c.mocks.steps).toEqual(stepMocks[locale]);
    for (const step of c.plugIn.steps) {
      expect(step.body, step.title).not.toMatch(/^["“]/);
    }
  });

  it('labels the mocks with the console strings', () => {
    const m = c.mocks;
    const labels = consoleLabels[locale];
    expect(m.hero.agent.needsApproval).toBe(labels.needsApproval);
    expect(m.hero.agent.maxCost).toBe(labels.maxCost);
    expect(m.spend.label).toBe(labels.maxCost);
    expect(m.hero.publish).toBe(labels.publish);
    expect(m.hero.tabs.try).toBe(labels.tryIt);
    expect(m.knowledge.title).toBe(labels.knowledge);
    expect(m.hero.approved).toBe(labels.approved);
    expect(m.approval.approved).toBe(labels.approved);
    expect(m.approval.askEvery).toBe(labels.needsApproval);
    expect(m.approval.tool).toBe('toko__refund_order');
    expect(m.spend.limitReached).toBe(labels.limitReached);
    expect(m.knowledge.reading).toBe(labels.reading);
    expect(m.knowledge.ready).toBe(labels.ready);
    expect(m.approval.replyPrompt).toBe(labels.replyPrompt);
  });

  it('says MCP and OAuth only in one short FAQ answer', () => {
    const paths = all.filter(([, value]) => /\bMCP\b|\bOAuth\b/.test(value)).map(([path]) => path);
    expect(paths).toEqual(['faq.items[6].a']);
    expect(c.faq.items[6]!.a.length).toBeLessThanOrEqual(160);
    expect('developers' in c.plugIn).toBe(false);
    expect(c.console.cards[2]!.body).toBe(toolsBody[locale]);
  });

  it('talks to visitors about their AI, as the research says', () => {
    const p = c.plugIn;
    expect(p.title).toBe(ai[locale].title);
    expect(p.line).toBe(ai[locale].line);
    expect(p.ask).toBe(ai[locale].ask);
    expect(p.names).toEqual(ai[locale].names);
    expect('trust' in p).toBe(false);
    for (const [path, value] of all.filter(([path]) => /^plugIn\./.test(path))) {
      expect(value, path).not.toMatch(/\bAI agents?\b|\bagen AI\b/);
    }
  });

  it('keeps MCP out of the hero and every heading', () => {
    for (const [path, value] of all.filter(([path]) => /^hero\.|\.title$|\.eyebrow$/.test(path))) {
      expect(value, path).not.toMatch(/\bMCP\b/);
    }
  });

  it('offers the cloud with three points and three ways to host it yourself', () => {
    const o = c.openSource;
    expect(o.title).toBe(openSource[locale].title);
    expect(o.cloud.cta).toBe(ctas[locale].nav);
    expect(o.cloud.points).toHaveLength(3);
    expect(o.selfHost.cta).toBe(openSource[locale].github);
    expect(o.selfHost.options.map(x => x.name)).toEqual(['Docker Compose', 'Docker image', openSource[locale].binary]);
    expect(o.selfHost.options.map(x => x.href)).toEqual([
      `${site.githubUrl}#run-with-docker`,
      `${site.githubUrl}/pkgs/container/oagent`,
      `${site.githubUrl}/releases`,
    ]);
    expect(o.selfHost.options[1]!.detail).toContain('ghcr.io/altalune-id/oagent');
    expect(o.selfHost.stack.length).toBeGreaterThan(0);
  });

  it('marks the named AI apps as trademarks of their owners', () => {
    expect(c.footer.trademarks).toBe(locale === 'en'
      ? 'ChatGPT, Claude and OpenAI are trademarks of their owners.'
      : 'ChatGPT, Claude, dan OpenAI adalah merek dagang milik pemiliknya masing-masing.');
    for (const [path, value] of all) {
      expect(value, path).not.toMatch(/Cursor|Gemini/);
    }
  });

  it('claims nothing the console does not have', () => {
    const banned = /tone picker|template|preset|guardrail|daily|monthly|harian|bulanan|rollback|version history|riwayat versi|widget|group chat|obrolan grup|learns your voice|budget per run|needs approval|perlu persetujuan/i;
    for (const [path, value] of all) {
      expect(value, path).not.toMatch(banned);
    }
    expect(c.control.approvals.body).toContain(locale === 'en' ? '"Ask every time"' : '"Selalu tanya"');
  });

  it('titles the steps as the setup spec says', () => {
    const [one, two] = c.plugIn.steps;
    expect(one!.title).toBe(locale === 'en' ? 'Add it to your AI.' : 'Tambahkan ke AI Anda.');
    expect(one!.body).toBe('');
    expect(two!.title).toBe(locale === 'en' ? 'Sign in to OAgent.' : 'Masuk ke OAgent.');
    expect(two!.body).toBe(locale === 'en' ? 'Your AI opens a sign-in page. Your password never goes to the AI.' : 'Asisten AI Anda membuka halaman masuk. Kata sandi tidak pernah diberikan ke AI.');
    for (const [path, value] of all) {
      expect(value, path).not.toMatch(/then paste the prompt|lalu tempel prompt/i);
    }
  });

  it('says the trust line once, in the AI section', () => {
    const matches = all.filter(([, value]) => (locale === 'en' ? /password never goes to the AI/i : /kata sandi tidak pernah diberikan ke AI/i).test(value));
    expect(matches.map(([path]) => path)).toEqual(['plugIn.steps[1].body']);
  });

  it('uses everyday Indonesian words', () => {
    if (locale === 'id') {
      for (const [path, value] of all) {
        expect(value, path).not.toMatch(/\bberkas\b|\butas\b|\bpengembang\b|masukkan saya/i);
      }
    }
  });

  it('applies the approved copy review', () => {
    const r = review[locale];
    expect(c.hero.sub).toBe(r.sub);
    expect(c.control.spend.title).toBe(r.spendTitle);
    expect(c.control.spend.body).toBe(r.spendBody);
    expect(c.control.approvals.body).toBe(r.approvals);
    expect(c.knowledge.body).toBe(r.knowledge);
    expect(c.faq.items[1]!.a).toBe(r.mistakes);
    expect(c.faq.items[6]!.a).toBe(r.apps);
    expect(c.footer.tagline).toBe(r.tagline);
    expect(c.pricing.note).toBe(r.pricingNote);
    expect(c.copyBar.value).toContain(site.mcpUrl);
  });

  it('builds the setup section from console labels and the Toko Batik Sari example', () => {
    const s = c.setup;
    expect(s.eyebrow).toBe(locale === 'en' ? 'Setup' : 'Atur');
    expect(s.labels).toEqual(setupLabels[locale]);
    expect(s.identity).toContain('Toko Batik Sari');
    expect(s.personaBefore).toMatch(/Bapak\/Ibu|Sir or Madam/);
    expect(s.personaAfter).toContain('Kak');
    expect(s.versions).toEqual(setupVersions[locale]);
    expect(s.publish).toBe(locale === 'en' ? 'Publish v2' : 'Publikasikan v2');
    expect(s.replyBefore).not.toBe(s.replyAfter);
  });

  it('drops the numbers from every eyebrow', () => {
    for (const [path, value] of all.filter(([path]) => /\.eyebrow$/.test(path))) {
      expect(value, path).toMatch(/^[^\d/]+$/);
    }
  });

  it('links the nav to the sections in page order', () => {
    expect(c.nav.links.map(link => link.href)).toEqual(['#setup', '#control', '#channels', '#console', '#open-source', '#faq']);
    expect(c.nav.links.map(link => link.label)).toEqual(navLabels[locale]);
  });

  it('links Channels to the ban-risk question', () => {
    expect(c.channels.risk).toBe(c.faq.items[4]!.q);
  });

  it('labels the new nav: pause, play, language and GitHub', () => {
    expect(c.nav.pauseLabel.length).toBeGreaterThan(0);
    expect(c.nav.playLabel.length).toBeGreaterThan(0);
    expect(c.nav.languageLabel.length).toBeGreaterThan(0);
    expect(c.nav.githubLabel).toContain('OAgent');
    expect('motionLabel' in c.nav).toBe(false);
  });

  it('names the brand OAgent in every user-facing string', () => {
    for (const [path, value] of all) {
      const text = value.replace(/https?:\/\/\S+/g, '').replace(/\S*altalune-id\/oagent\S*/g, '');
      expect(text, path).not.toMatch(/\boagent\b/);
    }
    expect(c.meta.title.startsWith('OAgent')).toBe(true);
    expect(c.footer.copyright).toBe(`© ${__BUILD_YEAR__} altalune.id`);
  });

  it('fills the console pictures with console labels', () => {
    const m = c.mocks.console;
    const t = consoleTitles[locale];
    expect(m.conversations.title).toBe(t.conversations);
    expect(m.conversations.step).toContain('#4821');
    expect(m.memory.title).toBe(t.memory);
    expect(m.memory.facts.length).toBeGreaterThanOrEqual(3);
    expect(m.memory.saved.length).toBeGreaterThan(0);
    expect(m.tools.title).toBe(t.tools);
    expect(m.tools.items.map(i => i.name)).toEqual(['web_search', 'check_order', 'toko__refund_order', apps[locale]]);
    expect(m.conversations.thanks.length).toBeGreaterThan(0);
    expect(m.tools.items.filter(i => i.approval)).toHaveLength(1);
    expect(m.tools.items.filter(i => i.approval).map(i => i.kind)).toEqual([m.tools.items[3]!.kind]);
    expect(m.tools.items.filter(i => ['Web', 'HTTP'].includes(i.kind)).some(i => i.approval)).toBe(false);
    expect(m.tools.needsApproval).toBe(consoleLabels[locale].needsApproval);
    expect(m.model.title).toBe(t.model);
    expect(m.model.keyLabel).toBe(t.keyLabel);
    expect(m.model.keySet).toBe(t.keySet);
    expect(m.model.keyValue).toMatch(/•{4,}/);
    expect(m.model.providers.map(p => p.name)).toEqual(['Anthropic', 'OpenAI-compatible']);
  });

  it('gives the hero card a max cost and the app tab the data-plane call', () => {
    expect(c.mocks.hero.agent.maxCostValue).toBe('$0.50');
    expect(c.mocks.hero.agent.tool).toBe(locale === 'en' ? 'Refund order' : 'Kembalikan dana');
    expect(c.mocks.hero.apiPath).toBe('POST /api/v1/agents/shop-support/runs');
  });

  it('describes the spend meter with the agreed alt and amount', () => {
    expect(c.mocks.spend.alt).toBe(spend[locale].alt);
    expect(c.mocks.spend.amount).toBe(spend[locale].amount);
  });

  it('draws the hero tabs as WhatsApp, the app and Try it only', () => {
    expect(Object.values(c.mocks.hero.tabs)).toEqual(tabs[locale]);
  });

  it('replaces the pm channel, FAQ 5 and hero alt copy', () => {
    expect(c.channels.body).toBe(replaced[locale].channels);
    expect(c.faq.items[4]!.a).toBe(replaced[locale].faq5);
    expect(c.mocks.hero.alt).toBe(replaced[locale].heroAlt);
    for (const word of replaced[locale].banRisk) {
      expect(c.faq.items[4]!.a).toContain(word);
    }
  });

  it('never says widget or web chat, and never promises an official API, a perfect agent or a built-in model', () => {
    const banned = /widget|web chat|obrolan web|business api|cloud api|always right|selalu benar|built-in model|model bawaan/i;
    for (const [path, value] of all) {
      expect(value, path).not.toMatch(banned);
    }
  });

  it('offers the website chat and the OpenAI SDKs without claiming a tie to OpenAI', () => {
    const website = locale === 'en' ? /website/ : /situs/;
    expect(c.channels.body).toMatch(website);
    expect(c.faq.items[0]!.a).toMatch(website);
    const sdk = c.faq.items[7]!;
    expect(sdk.q).toMatch(locale === 'en' ? /OpenAI SDKs/ : /SDK OpenAI/);
    expect(sdk.a).toContain(locale === 'en' ? 'agent\'s ID' : 'ID agen');
    for (const [path, value] of all) {
      expect(value, path).not.toMatch(/official OpenAI|OpenAI partner|powered by OpenAI|resmi OpenAI|mitra OpenAI/i);
    }
  });

  it('names no price in pricing or the FAQ', () => {
    for (const [path, value] of all.filter(([path]) => /^(?:pricing|faq)\./.test(path))) {
      expect(value, path).not.toMatch(/Rp|\$|USD|\d\s?(?:k|rb)\b/);
    }
  });

  it('mentions ChatGPT and Claude only where the AI builds the agent', () => {
    for (const [path, value] of all) {
      if (/ChatGPT|Claude/.test(value)) {
        expect(aiAllowed.some(rule => rule.test(path)), path).toBe(true);
      }
    }
  });
});
