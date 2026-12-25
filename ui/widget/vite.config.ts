import { fileURLToPath } from 'node:url';
import vue from '@vitejs/plugin-vue';
import { defineConfig } from 'vite';

import { baseAliases } from '../base/aliases';

export default defineConfig(({ mode }) => ({
  plugins: [vue()],
  resolve: { alias: baseAliases },
  define: {
    'process.env.NODE_ENV': '"production"',
    '__VUE_OPTIONS_API__': 'false',
    '__VUE_PROD_DEVTOOLS__': 'false',
    '__VUE_PROD_HYDRATION_MISMATCH_DETAILS__': 'false',
  },
  build: {
    lib: {
      entry: fileURLToPath(new URL(mode === 'loader' ? './src/loader.ts' : './src/inline.ts', import.meta.url)),
      formats: ['iife'],
      name: 'oagentWidgetBundle',
      fileName: () => (mode === 'loader' ? 'loader.js' : 'inline.js'),
    },
    outDir: 'dist',
    emptyOutDir: mode !== 'loader',
  },
}));
