<script setup lang="ts">
import instrumentSans from '@fontsource-variable/instrument-sans/files/instrument-sans-latin-wght-normal.woff2?url';
import jetbrainsMono from '@fontsource-variable/jetbrains-mono/files/jetbrains-mono-latin-wght-normal.woff2?url';
import { useHead } from '@unhead/vue';
import './styles/main.css';

useHead({
  link: [instrumentSans, jetbrainsMono].map(href => ({
    rel: 'preload',
    as: 'font',
    type: 'font/woff2',
    href,
    crossorigin: '',
  })),
});
</script>

<template>
  <RouterView />
</template>
