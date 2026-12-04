// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

import { readFileSync } from 'node:fs';
import { resolve } from 'node:path';
import { describe, expect, it } from 'vitest';
import before from '../../test/fixtures/perm-before.json';
import { ALL_PERMISSION_KEYS, PERM } from './permissionKeys';

// perm-before.json was recorded from the hand-kept PERM before it was generated (D2); a
// rename or a lost key breaks every gate that names it, so the generated PERM must keep them all.
describe('generated PERM', () => {
  it('keeps every hand-kept name with its exact key', () => {
    const generated: Record<string, string> = PERM;
    const lost = Object.entries(before as Record<string, string>).filter(([name, key]) => generated[name] !== key);
    expect(lost).toEqual([]);
  });

  it('names each key once and derives the name from the key', () => {
    const entries = Object.entries(PERM);
    expect(new Set(Object.values(PERM)).size).toBe(entries.length);
    for (const [name, key] of entries) {
      expect(name).toBe(key.toUpperCase().replace(/[.-]/g, '_'));
    }
  });

  it('is re-exported whole by permissionKeys.ts', () => {
    expect(ALL_PERMISSION_KEYS).toEqual(Object.values(PERM));
    const source = readFileSync(resolve(__dirname, 'permissionKeys.ts'), 'utf8');
    expect(source).not.toMatch(/^\s+[A-Z0-9_]+: '[a-z]/m);
  });
});
