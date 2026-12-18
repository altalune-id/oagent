import type { Ref } from 'vue';
import { onBeforeUnmount, watch } from 'vue';

const property = '--app-banner-h';

// useBannerOffset publishes the banner's height as --app-banner-h on <html>, so sticky bars and the sidebar sit below it; no banner clears it.
export function useBannerOffset(el: Ref<HTMLElement | undefined>) {
  const root = document.documentElement;
  let observer: ResizeObserver | undefined;

  function publish(node?: HTMLElement) {
    if (node) {
      root.style.setProperty(property, `${node.offsetHeight}px`);
    } else {
      root.style.removeProperty(property);
    }
  }

  function stop() {
    observer?.disconnect();
    observer = undefined;
  }

  watch(el, (node) => {
    stop();
    publish(node);
    if (node && typeof ResizeObserver !== 'undefined') {
      observer = new ResizeObserver(() => publish(node));
      observer.observe(node);
    }
  }, { immediate: true, flush: 'post' });

  onBeforeUnmount(() => {
    stop();
    publish();
  });
}
