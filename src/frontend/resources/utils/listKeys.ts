// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

/** Returns `count` stable keys for a fixed-length placeholder list, built outside the render map so no index reaches a `key`. */
export function placeholderKeys(prefix: string, count: number): string[] {
  return Array.from({ length: Math.max(0, count) }, (_, n) => `${prefix}-${n}`);
}

/**
 * Pairs each item with a key made of its own natural key plus how many earlier items shared it, so
 * rows without an id (log lines, driver pairs) keep a stable key when an unrelated row is added or removed.
 */
export function keyedByOccurrence<T>(items: readonly T[], keyOf: (item: T) => string): { key: string; item: T }[] {
  const seen = new Map<string, number>();
  return items.map((item) => {
    const base = keyOf(item);
    const n = seen.get(base) ?? 0;
    seen.set(base, n + 1);
    return { key: `${base}#${n}`, item };
  });
}
