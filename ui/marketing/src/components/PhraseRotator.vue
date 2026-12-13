<script setup lang="ts">
import { onBeforeUnmount, onMounted, shallowRef, useTemplateRef, watch } from 'vue';
import { useInView } from '../shared/composables/useInView';
import { useReducedMotion } from '../shared/composables/useReducedMotion';

const props = withDefaults(
  defineProps<{ phrases: string[], intervalMs?: number, highlight?: boolean }>(),
  {
    intervalMs: 2800,
    highlight: true,
  },
);

const root = useTemplateRef<HTMLElement>('root');
const inView = useInView(root);
const reduced = useReducedMotion();
const active = shallowRef(0);
let timer: ReturnType<typeof setInterval> | undefined;

function stop() {
  clearInterval(timer);
  timer = undefined;
}

function sync() {
  const run = props.phrases.length > 1 && inView.value && !reduced.value;
  if (!run) {
    stop();
    if (reduced.value) {
      active.value = 0;
    }
    return;
  }
  if (timer) {
    return;
  }
  timer = setInterval(() => {
    active.value = (active.value + 1) % props.phrases.length;
  }, props.intervalMs);
}

onMounted(() => watch([inView, reduced], sync, { immediate: true }));
onBeforeUnmount(stop);
</script>

<template>
  <span ref="root" class="phrase-rotator isolate">
    <span class="sr-only">{{ phrases[0] }}</span>
    <span aria-hidden="true" class="inline-grid max-w-full">
      <span
        v-for="(phrase, i) in phrases"
        :key="phrase"
        data-phrase
        class="col-start-1 row-start-1 justify-self-start text-balance"
        :class="i !== active && 'invisible'"
      >
        <span :class="i === active && highlight && 'phrase-highlight'"><template v-for="(word, w) in phrase.split(' ')" :key="w">{{ w ? " " : ""
        }}<span
          class="inline-block"
          :class="i === active && 'animate-rise-in'"
          :style="{ animationDelay: `${w * 60}ms` }"
        >{{ word }}</span></template></span>
      </span>
    </span>
  </span>
</template>
