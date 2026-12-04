// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

/** Must match `agent.BrowserCloseAgentMoved` in src/backend/core/agent/relay.go. */
export const AGENT_MOVED_CLOSE_CODE = 4010;

/** The agent reconnects within its one-minute backoff ceiling, so a few spaced tries cover it. */
export const AGENT_MOVED_REOPEN_DELAY_MS = 3000;
export const AGENT_MOVED_MAX_REOPENS = 5;

/**
 * Whether a closed session socket should be reopened by itself: only when the server said
 * the agent moved to another node, and only a bounded number of times in a row.
 */
export function shouldReopenAfterMove(closeCode: number, reopensSoFar: number): boolean {
  return closeCode === AGENT_MOVED_CLOSE_CODE && reopensSoFar < AGENT_MOVED_MAX_REOPENS;
}
