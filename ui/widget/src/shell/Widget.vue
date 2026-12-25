<script setup lang="ts">
import type { Chat } from '../chat';
import type { MessageKey } from '../i18n';
import type { Look, Scheme } from '../theme';

import { computed, nextTick, onBeforeUnmount, ref, watch } from 'vue';
import { translate } from '../i18n';
import { renderMarkdown } from '../markdown';
import CardView from './CardView.vue';
import { icon } from './icons';

const props = defineProps<{
  chat: Chat,
  view: {
    open: boolean,
    hidden: boolean,
    launcher: boolean,
    phone: boolean,
    keyboard: boolean,
    locale: string,
    scheme: Scheme,
    signinHandlers: number,
    framed?: boolean,
    draft?: string,
    logoLost?: boolean,
    renew?: (draft: string) => boolean,
  },
  look: Look,
}>();
const emit = defineEmits<{ open: [], close: [], signin: [], logoLost: [lost: boolean] }>();

const Markdown = (markdownProps: { source: string }) => renderMarkdown(markdownProps.source);
Markdown.props = ['source'];

const state = computed(() => props.chat.state);
const status = computed(() => state.value.status);
const t = (key: MessageKey, values?: Record<string, string | number>): string => translate(props.view.locale, key, values);
const texts = computed(() => props.look.texts[props.view.locale.toLowerCase().startsWith('id') ? 'id-ID' : 'en-US'] ?? {});
const title = computed(() => texts.value.title ?? t('title'));
const floating = computed(() => props.look.layout === 'bubble' || props.look.layout === 'panel');
// NOTE: an unavailable chat stays readable while open; only its launcher goes.
const shown = computed(() => !props.view.hidden && (!floating.value || props.view.open));
const launcher = computed(() => floating.value && !props.view.open && !props.view.hidden && props.view.launcher
  && status.value !== 'unavailable' && (status.value !== 'loading' || !!state.value.config));
const busy = computed(() => status.value === 'streaming' || status.value === 'tool');
const link = (name: string): string | undefined => state.value.config?.[name] as string | undefined;

watch(() => props.look.logo, () => emit('logoLost', false));
const logo = computed(() => props.view.logoLost ? undefined : props.look.logo);
const draft = ref('');
watch(() => props.view.draft, (kept) => {
  draft.value ||= kept ?? '';
}, { immediate: true });
const said = ref('');
// SECURITY: a draft is its writer's; the next visitor at the page never gets it.
watch([() => props.chat.state.identity, () => props.chat.state.left], ([identity, left], [before, leftBefore]) => {
  if (left !== leftBefore || (before && identity !== before)) {
    draft.value = '';
  }
});
watch(() => props.chat.state.items.length, (length) => {
  if (!length) {
    said.value = '';
  }
});
const hour = 3_600_000;
const day = 24 * hour;
const now = ref(Date.now());
const panel = ref<HTMLElement>();
const log = ref<HTMLElement>();
const area = ref<HTMLTextAreaElement>();
const opener = ref<HTMLElement>();

const calm = typeof matchMedia === 'function' && matchMedia('(prefers-reduced-motion: reduce)').matches;
const items = computed(() => {
  // NOTE: a tool with no result once the reply is over must not keep spinning.
  const all = busy.value ? state.value.items : state.value.items.filter(item => item.kind !== 'tool' || item.state !== 'running');
  // NOTE: with reduced motion a reply shows in one piece.
  return calm && busy.value && all.at(-1)?.kind === 'message' && (all.at(-1) as { role: string }).role === 'assistant' ? all.slice(0, -1) : all;
});
const writing = computed(() => {
  const last = items.value.at(-1);
  return busy.value && last?.kind === 'message' && last.role === 'user';
});

const capUntil = computed(() => state.value.retryAt ?? new Date(now.value).setUTCHours(24, 0, 0, 0));
const capped = computed(() => status.value === 'daily_cap' && capUntil.value > now.value);
const capTitle = computed(() => {
  const at = new Date(capUntil.value);
  const time = at.toLocaleTimeString(props.view.locale, { hour: 'numeric', minute: '2-digit' });
  return t(at.toDateString() === new Date(now.value).toDateString() ? 'capToday' : 'capTomorrow', { time });
});
const expires = computed(() => {
  const left = Math.min(...state.value.approvals.map(approval => Date.parse(approval.expiresAt))) - now.value;
  if (!Number.isFinite(left)) {
    return '';
  }
  // NOTE: a long wait is rounded down, so it never promises more time than there is.
  const [unit, n] = left >= day
    ? ['Day', Math.floor(left / day)] as const
    : left >= hour ? ['Hour', Math.floor(left / hour)] as const : ['', Math.max(1, Math.ceil(left / 60_000))] as const;
  return t(`expires${unit}${n === 1 ? 'One' : 'Many'}`, { n });
});
const waiting = computed(() => !!state.value.retryAt && state.value.retryAt > now.value);
// NOTE: each interrupt of one approval carries the whole preview, so it shows once.
const preview = computed(() => [...new Set(state.value.approvals.map(approval => approval.message))]
  .flatMap(message => message.split('\n'))
  .filter(line => line.trim())
  .map((line) => {
    const at = line.indexOf(': ');
    // NOTE: the server writes "server · tool" above that call's "key: value" lines.
    return at < 0 || line.slice(0, at).includes(' · ')
      ? { value: line, tool: line.includes(' · ') }
      : { key: line.slice(0, at), value: line.slice(at + 2) };
  }));
// SECURITY: nobody approves what they were not shown.
const unreadable = computed(() => state.value.approvals.some(approval => !approval.message.trim()));
const signinLink = computed(() => link('sign_in_url'));

let tick: ReturnType<typeof setTimeout> | undefined;
watch([() => state.value.retryAt, status], () => {
  clearTimeout(tick);
  now.value = Date.now();
  const at = state.value.retryAt;
  if (at && at > now.value) {
    tick = setTimeout(() => {
      now.value = Date.now();
    }, Math.min(at - now.value + 50, 2 ** 31 - 1));
  }
}, { immediate: true });
onBeforeUnmount(() => clearTimeout(tick));

watch(status, (next, before) => {
  if ((before === 'streaming' || before === 'tool') && next !== 'streaming' && next !== 'tool') {
    const last = state.value.items.findLast(item => item.kind === 'message' && item.role === 'assistant');
    said.value = last?.text ?? '';
  }
});

function toBottom(): void {
  void nextTick(() => {
    const box = log.value;
    if (!box) {
      return;
    }
    const card = box.querySelector('.approve');
    if (card) {
      box.scrollTop += card.getBoundingClientRect().top - box.getBoundingClientRect().top;
    } else {
      box.scrollTop = state.value.items.length ? box.scrollHeight : 0;
    }
  });
}
watch(() => [state.value.items.length, state.value.items.at(-1)?.text, status.value, shown.value], toBottom);

function grow(): void {
  const field = area.value;
  if (field) {
    field.style.height = 'auto';
    field.style.height = field.scrollHeight ? `${Math.min(field.scrollHeight, 120)}px` : '';
  }
}
watch(draft, () => void nextTick(grow));

async function ask(text: string): Promise<boolean> {
  if (props.view.renew?.(text)) {
    return false;
  }
  said.value = '';
  return props.chat.send(text);
}

async function submit(): Promise<void> {
  const text = draft.value;
  if (!text.trim() || busy.value || status.value === 'approval' || props.view.renew?.(text)) {
    return;
  }
  draft.value = '';
  if (!await ask(text) && !draft.value) {
    draft.value = text;
  }
}

async function retry(): Promise<void> {
  const text = await props.chat.retry();
  if (text && !draft.value) {
    draft.value = text;
  }
}

function signIn(): void {
  if (props.view.signinHandlers) {
    emit('signin');
  } else if (signinLink.value) {
    window.open(signinLink.value, '_blank', 'noopener,noreferrer');
  }
}

async function focusComposer(): Promise<void> {
  await nextTick();
  ((props.view.phone && floating.value) ? panel.value : area.value ?? panel.value)?.focus({ preventScroll: true });
}

function startNew(): void {
  props.chat.newChat();
  void focusComposer();
}

function onKey(event: KeyboardEvent): void {
  if (event.key === 'Escape' && floating.value && props.view.open) {
    event.preventDefault();
    emit('close');
  } else if (event.key === 'Enter' && !event.shiftKey && !event.isComposing && event.target === area.value) {
    event.preventDefault();
    void submit();
  } else if (event.key === 'Tab' && floating.value && props.view.phone && panel.value) {
    const all = [...panel.value.querySelectorAll<HTMLElement>('button:not([disabled]), textarea:not([disabled]), a[href], [tabindex="0"]')];
    const at = event.target as HTMLElement;
    const edge = event.shiftKey ? all[0] : all.at(-1);
    if (at === edge || at === panel.value) {
      event.preventDefault();
      (event.shiftKey ? all.at(-1) : all[0])?.focus();
    }
  }
}

defineExpose({
  focusComposer,
  draftText: (): string => draft.value,
  focusLauncher: async (): Promise<void> => {
    await nextTick();
    opener.value?.focus();
  },
});
</script>

<template>
  <div
    class="oa"
    :class="[look.layout === 'panel' ? 'side' : look.layout, { left: look.side === 'left', narrow: view.phone && floating, framed: view.framed }]"
    :data-scheme="view.scheme"
    :lang="view.locale"
    @keydown.stop="onKey"
    @keyup.stop
    @keypress.stop
  >
    <button
      v-if="launcher"
      ref="opener"
      type="button"
      class="launcher"
      :class="{ icon: !look.launcherText, logo: !!logo }"
      :aria-label="look.launcherText ? undefined : t('open', { title })"
      aria-expanded="false"
      @click="emit('open')"
    >
      <img v-if="logo" :src="logo" alt="" referrerpolicy="no-referrer" @error="emit('logoLost', true)">
      <component :is="icon('message', 26)" v-else />
      {{ look.launcherText }}
    </button>

    <section
      v-if="shown"
      ref="panel"
      class="panel"
      :role="floating ? 'dialog' : 'region'"
      :aria-label="title"
      :aria-modal="floating && view.phone ? 'true' : undefined"
      tabindex="-1"
    >
      <header class="head">
        <span class="mark">
          <img v-if="logo" :src="logo" alt="" referrerpolicy="no-referrer" @error="emit('logoLost', true)">
          <component :is="icon('message', 18)" v-else />
        </span>
        <h2>{{ title }}</h2>
        <button
          v-if="state.items.length && !busy && !['signin', 'daily_cap', 'loading', 'unavailable'].includes(status)"
          type="button"
          class="icon-btn"
          :aria-label="t('newChat')"
          :title="t('newChat')"
          @click="startNew"
        >
          <component :is="icon('pen', 20)" />
        </button>
        <button
          v-if="floating"
          type="button"
          class="icon-btn"
          :aria-label="t('close')"
          :title="t('close')"
          @click="emit('close')"
        >
          <component :is="icon('close', 20)" />
        </button>
      </header>

      <div ref="log" class="log" tabindex="0" role="log" aria-live="off" :aria-label="t('log')">
        <div v-if="!state.items.length && status !== 'failed' && status !== 'unavailable'" class="col start">
          <template v-if="status !== 'loading'">
            <div>
              <h3>{{ texts.greeting ?? t('greeting') }}</h3>
              <p v-if="texts.lead" class="lead">
                {{ texts.lead }}
              </p>
            </div>
            <div v-if="status === 'greeting'" class="asks">
              <button v-for="suggestion in texts.suggestions" :key="suggestion" type="button" class="ask" @click="ask(suggestion)">
                {{ suggestion }}
              </button>
              <button v-if="state.hasPrevious" type="button" class="btn" @click="chat.previousChat()">
                <component :is="icon('history')" />{{ t('back') }}
              </button>
            </div>
          </template>
        </div>
        <div v-else class="col">
          <template v-for="(item, at) in items" :key="`${at}:${item.kind}:${item.id}`">
            <p v-if="item.kind === 'tool'" class="tool">
              <span v-if="item.state === 'running'" class="spin" />
              <span v-else-if="item.state === 'done'" class="ok"><component :is="icon('check')" /></span>
              <span v-else class="bad"><component :is="icon('alert')" /></span>
              {{ item.text }}
            </p>
            <CardView v-else-if="item.kind === 'card'" :card="item.card" :locale="view.locale" />
            <p v-else-if="item.role === 'user'" class="me">
              <span class="sr">{{ t('you') }}</span>{{ item.text }}
            </p>
            <div v-else-if="item.text" class="bot">
              <span class="sr">{{ t('assistant') }}</span>
              <Markdown :source="item.text" />
            </div>
          </template>
          <div v-if="writing" class="dots">
            <i /><i /><i /><span class="sr">{{ t('writing') }}</span>
          </div>
          <p v-if="status === 'stopped'" class="tool">
            {{ t('stopped') }}
          </p>
          <div v-if="status === 'approval'" class="approve" role="group" :aria-label="t('approvalTitle')">
            <div class="hd">
              <h3>{{ t('approvalTitle') }}</h3>
              <p>{{ t('approvalHint') }} {{ expires }}</p>
            </div>
            <dl class="preview">
              <template v-for="(row, at) in preview" :key="at">
                <template v-if="row.key !== undefined">
                  <dt>{{ row.key }}</dt>
                  <dd>{{ row.value }}</dd>
                </template>
                <div v-else class="plain" :class="{ 'tool-name': row.tool }">
                  {{ row.value }}
                </div>
              </template>
            </dl>
            <div class="acts">
              <button type="button" class="btn" @click="chat.decline()">
                {{ t('decline') }}
              </button>
              <button type="button" class="btn main" :disabled="unreadable" @click="chat.approve()">
                {{ t('approve') }}
              </button>
            </div>
          </div>
          <div v-if="status === 'failed'" class="fail" role="alert">
            <p>
              <component :is="icon('alert')" />
              <span>{{ t(state.canRetry ? 'errorRetry' : 'errorAgain') }}</span>
            </p>
            <button v-if="state.canRetry" type="button" class="btn" :disabled="waiting" @click="retry">
              <component :is="icon('retry')" />{{ t('retry') }}
            </button>
          </div>
        </div>
      </div>

      <p v-if="status === 'unavailable'" class="strip" role="status">
        <component :is="icon('alert')" />{{ t('unavailable') }}
      </p>
      <p v-else-if="state.offline" class="strip" role="status">
        <component :is="icon('offline')" />{{ t('offline') }}
      </p>

      <div v-if="status === 'ended'" class="foot over">
        <div class="col">
          <h3>{{ t('endedTitle') }}</h3>
          <p v-if="state.items.length">
            {{ t('endedText') }}
          </p>
          <button type="button" class="btn main" @click="startNew">
            {{ t('startNew') }}
          </button>
        </div>
      </div>
      <div v-else-if="capped" class="foot over">
        <div class="col">
          <h3>{{ capTitle }}</h3>
          <p>{{ t('capText') }} {{ link('contact_url') ? t('capContact') : '' }}</p>
          <a v-if="link('contact_url')" class="btn main" :href="link('contact_url')" target="_blank" rel="noopener noreferrer">{{ t('contact') }}</a>
        </div>
      </div>
      <div v-else-if="status === 'signin'" class="foot over">
        <div class="col">
          <h3>{{ t('signinTitle') }}</h3>
          <p>{{ t('signinText') }}</p>
          <button v-if="view.signinHandlers || signinLink" type="button" class="btn main" @click="signIn">
            {{ t('signIn') }}
          </button>
        </div>
      </div>
      <form v-else-if="!state.unknown" class="foot" @submit.prevent="submit">
        <div class="col">
          <div class="field">
            <textarea
              ref="area"
              v-model="draft"
              rows="1"
              :aria-label="t('question')"
              :placeholder="t(status === 'approval' ? 'composerApproval' : state.offline ? 'composerOffline' : 'composer')"
              :disabled="status === 'approval'"
            />
            <button v-if="busy" type="button" class="send" :aria-label="t('stop')" @click="$event.detail > 1 || chat.stop()">
              <component :is="icon('square', 16, 'solid')" />
            </button>
            <button v-else type="submit" class="send" :aria-label="t('send')" :disabled="!draft.trim() || state.offline || waiting || status === 'approval' || status === 'loading' || status === 'unavailable'">
              <component :is="icon('up', 20)" />
            </button>
          </div>
          <p v-if="!view.keyboard" class="notice">
            {{ t('notice') }}
            <a v-if="link('privacy_url')" :href="link('privacy_url')" target="_blank" rel="noopener noreferrer">{{ t('privacy') }}</a>
          </p>
        </div>
      </form>
    </section>

    <div class="sr" role="status">
      {{ said }}
    </div>
  </div>
</template>
