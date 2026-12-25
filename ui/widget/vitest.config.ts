import node from '@oagent/vitest-config/node';
import vue from '@vitejs/plugin-vue';
import { defineConfig, mergeConfig } from 'vitest/config';

import { baseAliases } from '../base/aliases';

export default mergeConfig(
  node,
  defineConfig({
    plugins: [vue()],
    resolve: { alias: baseAliases },
    test: {
      coverage: {
        include: ['src/**/*.{ts,vue}'],
        exclude: ['src/**/*.test.ts', 'src/testing/**', 'src/inline.ts', 'src/loader.ts'],
        thresholds: { lines: 90, functions: 90, statements: 90, branches: 85 },
      },
    },
  }),
);
