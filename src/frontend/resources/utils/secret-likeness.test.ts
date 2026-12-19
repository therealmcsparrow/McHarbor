// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

import { readFileSync } from 'node:fs';
import { resolve } from 'node:path';
import { describe, expect, it } from 'vitest';
import { isSecretLike } from './secret-likeness';

type Case = { key: string; value: string; want: boolean };

// cases.yaml holds one flow mapping per line; this reads exactly that shape so the frontend runs
// the same table as Go without a YAML dependency.
function cases(): Case[] {
  const text = readFileSync(resolve(__dirname, '../../../contracts/secretlike/cases.yaml'), 'utf8');
  const out: Case[] = [];
  for (const line of text.split('\n')) {
    const m = /^\s+- \{ (.*) \}\s*$/.exec(line);
    if (!m) continue;
    const row: Record<string, string | boolean> = {};
    for (const kv of m[1]!.matchAll(/(\w+): ("(?:[^"\\]|\\.)*"|true|false)/g)) {
      row[kv[1]!] = JSON.parse(kv[2]!) as string | boolean;
    }
    out.push(row as Case);
  }
  return out;
}

describe('secret-likeness shared table', () => {
  const table = cases();

  it('reads every row of the table', () => {
    expect(table.length).toBeGreaterThanOrEqual(40);
  });

  it.each(table)('isSecretLike($key, $value) is $want', ({ key, value, want }) => {
    expect(isSecretLike(key, value)).toBe(want);
  });

  it('never flags a reference, an interpolation or a UUID, whatever the name', () => {
    const keys = ['DB_PASSWORD', 'API_TOKEN', 'SECRET', 'PRIVATE_KEY', 'AUTH', 'DSN', 'APP'];
    const alpha = 'ABCDEFGHIJKLMNOPQRSTUVWXYZ0123456789_';
    let seed = 7;
    const next = (n: number) => {
      seed = (seed * 1103515245 + 12345) % 2147483648;
      return seed % n;
    };
    const hex = (len: number) => Array.from({ length: len }, () => '0123456789abcdef'[next(16)]).join('');
    for (let i = 0; i < 2000; i++) {
      const key = keys[next(keys.length)]!;
      const name =
        'ABCDEFGHIJKLMNOPQRSTUVWXYZ'[next(26)]! +
        Array.from({ length: next(20) }, () => alpha[next(alpha.length)]).join('');
      const uuid = `${hex(8)}-${hex(4)}-${hex(4)}-${hex(4)}-${hex(12)}`;
      for (const v of [`\${secret:${name}}`, `\${${name}}`, `prefix-\${secret:${name}}-suffix`, uuid]) {
        expect(isSecretLike(key, v)).toBe(false);
      }
    }
  });
});
