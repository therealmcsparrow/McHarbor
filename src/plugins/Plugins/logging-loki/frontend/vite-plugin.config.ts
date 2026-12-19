// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

import { defineConfig } from 'vite';
import react from '@vitejs/plugin-react';
import path from 'path';
import fs from 'fs';
import { fileURLToPath } from 'url';

const __dirname = path.dirname(fileURLToPath(import.meta.url));
const slug = 'logging-loki';

// The plugin sits at src/plugins/Plugins/<slug>/frontend; three levels up is src/plugins, and
// the host frontend whose shared UI gets bundled is its sibling src/frontend.
const repoRoot = path.resolve(__dirname, '../../../');
const hostSrc = path.resolve(repoRoot, '..', 'frontend');

if (!fs.existsSync(hostSrc)) {
  throw new Error(`vite-plugin.config.ts: host frontend not found at ${hostSrc}.`);
}

const own = (pkg: string) => path.resolve(__dirname, 'node_modules', pkg);

export default defineConfig({
  plugins: [react()],
  resolve: {
    alias: {
      '@': path.resolve(__dirname, 'src'),
      '@core': path.resolve(hostSrc, 'core'),
      '@resources': path.resolve(hostSrc, 'resources'),
      '@modules': path.resolve(hostSrc, 'modules'),
      '@tabler/icons-react': own('@tabler/icons-react'),
      react: own('react'),
      'react/jsx-runtime': own('react/jsx-runtime.js'),
      'react-dom': own('react-dom'),
      'react-dom/client': own('react-dom/client'),
      // Host components the page renders (gated buttons, TablePage) import these too; one copy
      // each keeps them on the same QueryClient, table and i18n instance as the page.
      'react-i18next': own('react-i18next'),
      i18next: own('i18next'),
      '@tanstack/react-query': own('@tanstack/react-query'),
      '@tanstack/react-table': own('@tanstack/react-table'),
    },
    dedupe: ['react', 'react-dom', 'react-i18next', 'i18next', '@tanstack/react-query', '@tanstack/react-table'],
  },
  define: {
    'process.env.NODE_ENV': JSON.stringify('production'),
  },
  build: {
    outDir: path.resolve(__dirname, '../frontend'),
    emptyOutDir: false,
    lib: {
      entry: path.resolve(__dirname, 'src/index.tsx'),
      formats: ['umd'],
      name: `McharborPlugin_${slug.replace(/-/g, '_')}`,
      fileName: () => `${slug}.umd.cjs`,
    },
    rollupOptions: {
      output: {
        banner: "globalThis.process = { env: { NODE_ENV: 'production' }, emit: function () {} };",
        inlineDynamicImports: true,
      },
    },
  },
  server: {
    fs: { allow: [__dirname, hostSrc, repoRoot, path.resolve(repoRoot, '..')] },
  },
});
