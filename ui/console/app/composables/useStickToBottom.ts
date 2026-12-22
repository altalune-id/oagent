import type { WatchSource } from 'vue';
import { nextTick, onBeforeUnmount, onMounted, ref, watch } from 'vue';

export const nearBottomPx = 120;

function gap() {
  return document.documentElement.scrollHeight - window.scrollY - window.innerHeight;
}

// useStickToBottom opens the window at the bottom and follows source while the reader is near the bottom; keepPosition holds the view still while older content is prepended.
export function useStickToBottom(source: WatchSource<unknown>) {
  const near = ref(true);
  const onScroll = () => {
    near.value = gap() <= nearBottomPx;
  };

  function toBottom() {
    window.scrollTo({ top: document.documentElement.scrollHeight });
    near.value = true;
  }

  async function keepPosition(prepend: () => Promise<unknown>) {
    const before = document.documentElement.scrollHeight;
    await prepend();
    await nextTick();
    window.scrollBy({ top: document.documentElement.scrollHeight - before });
  }

  watch(source, () => {
    if (near.value) {
      void nextTick(toBottom);
    }
  }, { flush: 'post' });
  onMounted(() => {
    window.addEventListener('scroll', onScroll, { passive: true });
    void nextTick(toBottom);
  });
  onBeforeUnmount(() => window.removeEventListener('scroll', onScroll));

  return { near, toBottom, keepPosition };
}
