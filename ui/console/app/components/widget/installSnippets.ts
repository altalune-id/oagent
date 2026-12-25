export const installForms = ['script', 'frame', 'page', 'link'] as const;
export type InstallForm = (typeof installForms)[number];

export interface InstallTarget {
  // base is where the widget is served and tokenUrl where a backend mints; an embed host serves only the first.
  base: string;
  tokenUrl: string;
  widget: string;
  // scriptUrl is where a separate host serves the loader; empty when base does.
  scriptUrl: string;
  // inElement is the container layout, which draws into an element of the page.
  inElement: boolean;
}

const entities: Record<string, string> = { '&': '&amp;', '"': '&quot;', '<': '&lt;', '>': '&gt;' };

// SECURITY: every value lands in markup or script that a person pastes into their own site.
function attr(value: string): string {
  return value.replace(/[&"<>]/g, c => entities[c]!);
}

function js(value: string): string {
  return JSON.stringify(value).replace(/</g, '\\u003c');
}

const slot = (t: InstallTarget) => (t.inElement ? ['<div id="chat"></div>'] : []);

function loader(t: InstallTarget, form: 'script' | 'frame', signed: boolean): string[] {
  return [
    ...slot(t),
    signed ? '<script' : '<script async',
    ...(t.scriptUrl ? [`  src="${attr(t.scriptUrl)}"`, `  data-api="${attr(t.base)}"`] : [`  src="${attr(t.base)}/widget/v1/loader.js"`]),
    `  data-key="${attr(t.widget)}"`,
    ...(form === 'frame' ? ['  data-form="iframe"'] : []),
    ...(t.inElement ? ['  data-target="#chat"'] : []),
    ...(signed ? ['  data-manual'] : []),
    '></script>',
  ];
}

export function anonymousSnippet(t: InstallTarget, form: InstallForm): string {
  if (form === 'page') {
    return ['<iframe', `  src="${attr(t.base)}/embed/${attr(t.widget)}"`, '  title="Chat"', '  width="100%" height="640"', '></iframe>'].join('\n');
  }
  return form === 'link' ? `${t.base}/embed/${t.widget}` : loader(t, form, false).join('\n');
}

export function signedSnippet(t: InstallTarget, form: 'script' | 'frame'): string {
  return [
    ...loader(t, form, true),
    '<script>',
    '  window.oagentWidget.init({',
    '    getToken: () => fetch("/chat-token").then(response => response.text()),',
    '  });',
    '</script>',
  ].join('\n');
}

export function mintSnippet(t: InstallTarget): string {
  return [
    'app.get("/chat-token", requireSignIn, async (req, res) => {',
    `  const response = await fetch(${js(t.tokenUrl)}, {`,
    '    method: "POST",',
    '    headers: {',
    `      "Authorization": \`Bearer \${process.env.OAGENT_API_KEY}\`,`,
    '      "Content-Type": "application/json",',
    '    },',
    `    body: JSON.stringify({ widget: ${js(t.widget)}, user: req.user.id }),`,
    '  });',
    '  const { token } = await response.json();',
    '  res.send(token);',
    '});',
  ].join('\n');
}

export function cspDirectives(form: InstallForm): string[] {
  return { script: ['script-src', 'connect-src'], frame: ['script-src', 'frame-src'], page: ['frame-src'], link: [] }[form];
}
