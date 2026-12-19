// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

/** How far either side of a linked timestamp the viewer reads. */
export const LOG_WINDOW_MS = 2 * 60 * 1000;

export type LogWindow = { since: string; until: string };

/** The time range around a linked timestamp, or undefined when the link carries none. */
export function logWindowAround(at: string): LogWindow | undefined {
  const ms = Date.parse(at);
  if (Number.isNaN(ms)) return undefined;
  return {
    since: new Date(ms - LOG_WINDOW_MS).toISOString(),
    until: new Date(ms + LOG_WINDOW_MS).toISOString(),
  };
}

const LEADING_STAMP = /^(\d{4}-\d{2}-\d{2}T[\d:.]+(?:Z|[+-]\d{2}:\d{2}))\s/;

/**
 * The index of the line stamped nearest to `at`, or -1 when no line carries a timestamp. Lines are
 * read as the container API returns them: an RFC 3339 stamp, a space, then the message.
 */
export function nearestLineIndex(lines: string[], at: string): number {
  const target = Date.parse(at);
  if (Number.isNaN(target)) return -1;
  let best = -1;
  let bestGap = Number.POSITIVE_INFINITY;
  lines.forEach((line, index) => {
    const match = LEADING_STAMP.exec(line);
    if (!match) return;
    const gap = Math.abs(Date.parse(match[1] ?? '') - target);
    if (gap < bestGap) {
      best = index;
      bestGap = gap;
    }
  });
  return best;
}
