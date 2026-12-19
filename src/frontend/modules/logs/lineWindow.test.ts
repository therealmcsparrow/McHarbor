// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

import { describe, expect, it } from 'vitest';
import { logWindowAround, nearestLineIndex } from './lineWindow';

describe('log window around a linked timestamp', () => {
  it('reads two minutes either side of the hit', () => {
    expect(logWindowAround('2026-12-19T10:00:00Z')).toEqual({
      since: '2026-12-19T09:58:00.000Z',
      until: '2026-12-19T10:02:00.000Z',
    });
  });

  it('has no window for a timestamp it cannot read', () => {
    expect(logWindowAround('later')).toBeUndefined();
  });

  it('finds the line stamped nearest the hit, whichever order the lines are in', () => {
    const lines = [
      '2026-12-19T10:00:01.000000000Z first',
      '2026-12-19T10:00:05.400000000Z the hit',
      '2026-12-19T10:00:09.000000000Z last',
    ];
    expect(nearestLineIndex(lines, '2026-12-19T10:00:05.5Z')).toBe(1);
    expect(nearestLineIndex([...lines].reverse(), '2026-12-19T10:00:05.5Z')).toBe(1);
  });

  it('skips lines with no timestamp and answers -1 when none has one', () => {
    expect(nearestLineIndex(['continuation', '2026-12-19T10:00:05Z x'], '2026-12-19T10:00:05Z')).toBe(1);
    expect(nearestLineIndex(['plain'], '2026-12-19T10:00:05Z')).toBe(-1);
  });
});
