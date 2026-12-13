<script setup lang="ts">
import type { SiteCopy } from '../content';
import { computed } from 'vue';
import FaqList from '../components/FaqList.vue';
import { site } from '../site';

const props = defineProps<{ copy: SiteCopy['faq'] }>();

const lastAnswer = computed(() => props.copy.items[5]!.a.replace(site.githubUrl, ''));
</script>

<template>
  <section id="faq" class="section-y">
    <div class="mx-auto max-w-6xl px-4 md:px-6">
      <FaqList :eyebrow="copy.eyebrow" :title="copy.title" :items="copy.items">
        <template #item-6>
          <p>{{ lastAnswer }}<a class="link" :href="site.githubUrl">{{ site.githubUrl }}</a></p>
        </template>
      </FaqList>
    </div>
  </section>
</template>
