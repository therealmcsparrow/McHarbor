// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

import { readFileSync } from 'node:fs';
import { resolve } from 'node:path';
import type { ApiResponse } from '@core/api/client';

export type EnvelopeCase = {
  name: string;
  status: number;
  body: string;
  error: string;
  code: string;
  detail: string;
  request_id: string;
  envelope: ApiResponse<unknown>;
};

const dir = resolve(__dirname, '../../contracts/errorenvelope');

// cases.yaml holds one flow-mapping per line, so this reads that shape without a YAML dependency.
export function envelopeCases(): EnvelopeCase[] {
  const out: EnvelopeCase[] = [];
  for (const line of readFileSync(resolve(dir, 'cases.yaml'), 'utf8').split('\n')) {
    const m = /^\s+- \{ (.*) \}\s*$/.exec(line);
    if (!m) continue;
    const row: Record<string, string | number> = {};
    for (const kv of m[1]!.matchAll(/(\w+): ("(?:[^"\\]|\\.)*"|-?\d+)/g)) {
      row[kv[1]!] = JSON.parse(kv[2]!) as string | number;
    }
    out.push({ ...(row as Omit<EnvelopeCase, 'envelope'>), envelope: JSON.parse(String(row.body)) as ApiResponse });
  }
  return out;
}

export function contractAccepts(): number[] {
  const text = readFileSync(resolve(dir, 'envelope.yaml'), 'utf8');
  const m = /^accepts: \[([\d,\s]*)\]/m.exec(text);
  return (m?.[1] ?? '').split(',').map((s) => Number(s.trim()));
}
