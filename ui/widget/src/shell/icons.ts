import type { VNode } from 'vue';
import { h } from 'vue';

const paths = {
  message: ['M2.992 16.342a2 2 0 0 1 .094 1.167l-1.065 3.29a1 1 0 0 0 1.236 1.168l3.413-.998a2 2 0 0 1 1.099.092a10 10 0 1 0-4.777-4.719'],
  close: ['M18 6L6 18M6 6l12 12'],
  pen: ['M12 3H5a2 2 0 0 0-2 2v14a2 2 0 0 0 2 2h14a2 2 0 0 0 2-2v-7', 'M18.375 2.625a1 1 0 0 1 3 3l-9.013 9.014a2 2 0 0 1-.853.505l-2.873.84a.5.5 0 0 1-.62-.62l.84-2.873a2 2 0 0 1 .506-.852z'],
  up: ['m5 12l7-7l7 7m-7 7V5'],
  square: ['M5 3h14a2 2 0 0 1 2 2v14a2 2 0 0 1-2 2H5a2 2 0 0 1-2-2V5a2 2 0 0 1 2-2z'],
  check: ['M20 6L9 17l-5-5'],
  alert: ['M12 2a10 10 0 1 0 0 20a10 10 0 0 0 0-20z', 'M12 8v4m0 4h.01'],
  retry: ['M21 12a9 9 0 1 1-9-9c2.52 0 4.93 1 6.74 2.74L21 8', 'M21 3v5h-5'],
  history: ['M3 12a9 9 0 1 0 9-9a9.75 9.75 0 0 0-6.74 2.74L3 8', 'M3 3v5h5m4-1v5l4 2'],
  offline: ['M12 20h.01M8.5 16.429a5 5 0 0 1 7 0M5 12.859a10 10 0 0 1 5.17-2.69m8.83 2.69a10 10 0 0 0-2.007-1.523M2 8.82a15 15 0 0 1 4.177-2.643M22 8.82a15 15 0 0 0-11.288-3.764M2 2l20 20'],
};

export function icon(name: keyof typeof paths, size = 16, extra = ''): VNode {
  return h(
    'svg',
    { 'class': `ic ${extra}`, 'width': size, 'height': size, 'viewBox': '0 0 24 24', 'aria-hidden': 'true' },
    paths[name].map(d => h('path', { d })),
  );
}
