<script setup lang="ts">
import { onMounted, shallowRef, watch } from 'vue';
import { useInView } from '../shared/composables/useInView';

const props = defineProps<{ label: string, href: string, after: string }>();

const target = shallowRef<HTMLElement | null>(null);
const inView = useInView(target);
const shown = shallowRef(false);

function update() {
  shown.value = !!target.value && !inView.value && target.value.getBoundingClientRect().bottom < 0;
}

onMounted(() => {
  target.value = document.getElementById(props.after);
  update();
  watch(inView, update);
});
</script>

<template>
  <div v-if="shown" class="sticky-cta fixed inset-x-0 bottom-0 z-40 border-t-2 border-[var(--brutal-line)] bg-base-100 px-4 pt-2.5 pb-[calc(0.625rem+env(safe-area-inset-bottom))] sm:hidden">
    <a class="btn btn-primary btn-shove btn-block" :href="href">{{ label }}</a>
  </div>
</template>
