#!/usr/bin/env node
// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

import { execFileSync } from 'node:child_process';
import { readFileSync, writeFileSync } from 'node:fs';
import { dirname, join } from 'node:path';
import { fileURLToPath } from 'node:url';

const root = join(dirname(fileURLToPath(import.meta.url)), '..', '..');
const backend = join(root, 'src', 'backend');
const target = join(root, 'src', 'frontend', 'core', 'auth', 'permissionKeys.gen.ts');
const check = process.argv.includes('--check');

// cmd/permdump renders the file itself, so the Go freshness test and this script share one renderer.
const rendered = execFileSync('go', ['run', './cmd/permdump', '-format', 'ts'], {
  cwd: backend,
  env: { ...process.env, GOTOOLCHAIN: 'auto', GOWORK: 'off' },
  encoding: 'utf8',
  stdio: ['ignore', 'pipe', 'inherit'],
});

let current = null;
try {
  current = readFileSync(target, 'utf8').replace(/\r\n/g, '\n');
} catch {
  current = null;
}

if (check) {
  if (current !== rendered) {
    console.error('permissionKeys.gen.ts is stale; run: node scripts/rbac/gen-permission-keys.mjs');
    process.exit(1);
  }
  console.log('permissionKeys.gen.ts is fresh');
} else if (current === rendered) {
  console.log('permissionKeys.gen.ts unchanged');
} else {
  writeFileSync(target, rendered);
  console.log(`wrote ${target}`);
}
