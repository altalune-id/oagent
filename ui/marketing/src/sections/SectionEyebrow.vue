<script setup lang="ts">
defineProps<{ text: string }>();
</script>

<template>
  <p class="font-mono text-eyebrow font-semibold uppercase">
    {{ text }}
  </p>
</template>
