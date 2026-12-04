// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

import { describe, expect, it } from 'vitest';
import { AGENT_MOVED_CLOSE_CODE, AGENT_MOVED_MAX_REOPENS, shouldReopenAfterMove } from './agentMoved';

describe('shouldReopenAfterMove', () => {
  it('reopens only on the moved-agent close code', () => {
    expect(shouldReopenAfterMove(AGENT_MOVED_CLOSE_CODE, 0)).toBe(true);
    for (const code of [1000, 1001, 1006, 4001, 4002, 4003]) {
      expect(shouldReopenAfterMove(code, 0)).toBe(false);
    }
  });

  it('stops after the bounded number of reopens in a row', () => {
    expect(shouldReopenAfterMove(AGENT_MOVED_CLOSE_CODE, AGENT_MOVED_MAX_REOPENS - 1)).toBe(true);
    expect(shouldReopenAfterMove(AGENT_MOVED_CLOSE_CODE, AGENT_MOVED_MAX_REOPENS)).toBe(false);
  });

  it('matches the backend browser close code', () => {
    expect(AGENT_MOVED_CLOSE_CODE).toBe(4010);
  });
});
