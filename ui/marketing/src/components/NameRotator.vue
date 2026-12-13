<script setup lang="ts">
import { computed, onMounted, onUnmounted, shallowRef, useTemplateRef, watch } from 'vue';
import { useInView } from '../shared/composables/useInView';
import { useReducedMotion } from '../shared/composables/useReducedMotion';

const props = withDefaults(defineProps<{ names: string[], intervalMs?: number }>(), { intervalMs: 2800 });

const last = computed(() => props.names.length - 1);
const index = shallowRef(last.value);
const played = shallowRef(false);
const root = useTemplateRef<HTMLElement>('root');
const inView = useInView(root, { once: true });
const reduced = useReducedMotion();
let timer: ReturnType<typeof setTimeout> | undefined;

function stop() {
  clearTimeout(timer);
  timer = undefined;
  index.value = last.value;
}

function step(i: number) {
  index.value = i;
  if (i < last.value) {
    timer = setTimeout(step, props.intervalMs, i + 1);
  } else {
    timer = undefined;
  }
}

onMounted(() =>
  watch([inView, reduced], ([visible, isReduced]) => {
    if (isReduced) {
      stop();
      return;
    }
    if (visible && !played.value) {
      played.value = true;
      timer = setTimeout(step, 0, 0);
    }
  }, { immediate: true }),
);
onUnmounted(() => clearTimeout(timer));
</script>

<template>
  <span ref="root">
    <span data-name aria-hidden="true" class="font-bold">{{ names[index] }}</span>
    <span class="sr-only">{{ names.join(', ') }}</span>
  </span>
</template>
