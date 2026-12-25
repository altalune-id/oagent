import type { VNode } from 'vue';
import { h } from 'vue';

import { safeUrl } from './links';

type Node = VNode | string;

// SECURITY: every quantifier is bounded or excludes its own opener, so model output cannot stall the page.
const inline = /`([^`\n]+)`|(!?)\[([^[\]\n]{0,500})\]\(([^\s()]{0,2000})\)|\*\*([^\n]{1,1000}?)\*\*|\*([^\s*](?:[^*\n]{0,1000}[^\s*])?)\*|(https:\/\/[^\s<>"'`]+)/g;
const fence = /^\s{0,3}```/;
const heading = /^\s{0,3}#{1,6}\s+(\S.*)$/;
const item = /^\s{0,3}(?:[-*+]|(\d{1,9})[.)])\s(.*)$/;

function anchor(href: string, children: Node[]): VNode {
  return h('a', { href, target: '_blank', rel: 'noopener noreferrer nofollow' }, children);
}

function spans(text: string): Node[] {
  const out: Node[] = [];
  let last = 0;
  for (const match of text.matchAll(inline)) {
    const [whole, code, bang, label, target, bold, italic, bare] = match;
    out.push(text.slice(last, match.index));
    last = match.index + whole.length;
    if (code !== undefined) {
      out.push(h('code', code));
    } else if (label !== undefined) {
      const href = bang ? undefined : safeUrl(target);
      out.push(...(href ? [anchor(href, spans(label))] : spans(label)));
    } else if (bold !== undefined) {
      out.push(h('strong', spans(bold)));
    } else if (italic !== undefined) {
      out.push(h('em', spans(italic)));
    } else {
      // NOTE: a regex anchored at the end goes quadratic on a long run of these.
      let end = bare!.length;
      while (end && '.,;:!?)]*_'.includes(bare![end - 1]!)) {
        end--;
      }
      const trimmed = bare!.slice(0, end);
      const href = safeUrl(trimmed);
      out.push(href ? anchor(href, [trimmed]) : trimmed, bare!.slice(trimmed.length));
    }
  }
  out.push(text.slice(last));
  return out.filter(node => node !== '');
}

/** A small markdown subset as VNodes: text is never parsed as HTML and images are never loaded. */
export function renderMarkdown(source: string): VNode[] {
  const out: VNode[] = [];
  const lines = source.split(/\r?\n/);
  let paragraph: string[] = [];
  let list: { start?: number, items: string[] } | undefined;
  const flush = (): void => {
    if (paragraph.length) {
      out.push(h('p', paragraph.flatMap((line, i) => (i ? [h('br'), ...spans(line)] : spans(line)))));
      paragraph = [];
    }
    if (list) {
      const items = list.items.map(text => h('li', spans(text)));
      out.push(list.start === undefined ? h('ul', items) : h('ol', list.start === 1 ? {} : { start: list.start }, items));
      list = undefined;
    }
  };
  for (let i = 0; i < lines.length; i++) {
    const line = lines[i]!;
    const title = heading.exec(line);
    const entry = item.exec(line);
    if (fence.test(line)) {
      flush();
      const code: string[] = [];
      while (++i < lines.length && !fence.test(lines[i]!)) {
        code.push(lines[i]!);
      }
      out.push(h('pre', [h('code', code.join('\n'))]));
    } else if (!line.trim()) {
      flush();
    } else if (title) {
      flush();
      out.push(h('p', [h('strong', spans(title[1]!))]));
    } else if (entry) {
      const start = entry[1] === undefined ? undefined : Number(entry[1]);
      if (paragraph.length || (list && (list.start === undefined) !== (start === undefined))) {
        flush();
      }
      list ??= { start, items: [] };
      list.items.push(entry[2]!.trim());
    } else {
      if (list) {
        flush();
      }
      paragraph.push(line);
    }
  }
  flush();
  return out;
}
