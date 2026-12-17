// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

import path from 'node:path';
import { fileURLToPath } from 'node:url';

const here = path.dirname(fileURLToPath(import.meta.url));
const hostSrc = path.resolve(here, '../../../../frontend');
const hostModules = path.join(hostSrc, 'node_modules');
const shared = ['react', 'react-dom', '@testing-library/react', '@testing-library/jest-dom', 'vitest'];

// The plugin has no node_modules of its own in a checkout; tests borrow the host's.
export default {
  resolve: {
    alias: shared.map((name) => ({
      find: new RegExp(`^${name.replace(/[/]/g, '\\/')}(\\/.*)?$`),
      replacement: `${path.join(hostModules, name)}$1`,
    })),
    dedupe: shared,
  },
  server: { fs: { allow: [here, hostSrc, path.resolve(hostSrc, '..')] } },
  test: {
    root: here,
    environment: 'jsdom',
    globals: true,
    setupFiles: ['./test-setup.ts'],
    include: ['src/**/*.test.{ts,tsx}'],
  },
};
