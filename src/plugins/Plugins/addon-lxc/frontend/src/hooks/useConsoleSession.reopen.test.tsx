// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

import { act, renderHook } from '@testing-library/react';
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest';
import { AGENT_MOVED_CLOSE_CODE, AGENT_MOVED_MAX_REOPENS, AGENT_MOVED_REOPEN_DELAY_MS } from '@resources/utils/agentMoved';

const tickets = vi.hoisted(() => ({ issued: 0 }));
vi.mock('./useContainers', () => ({
  useConsoleTicket: () => ({
    mutateAsync: async () => {
      tickets.issued += 1;
      return { ticket: `t${tickets.issued}`, viewers: 1 };
    },
  }),
}));
vi.mock('@xterm/xterm', () => ({
  Terminal: class {
    cols = 80;
    rows = 24;
    loadAddon() {}
    open() {}
    write() {}
    dispose() {}
    onData() {}
    onResize() {}
  },
}));
vi.mock('@xterm/addon-fit', () => ({ FitAddon: class { fit() {} } }));

import { useConsoleSession } from './useConsoleSession';
import type { Container } from '../types';

class FakeSocket {
  static opened: FakeSocket[] = [];
  static readonly OPEN = 1;
  readyState = 0;
  binaryType = 'blob';
  onopen: (() => void) | null = null;
  onclose: ((evt: CloseEvent) => void) | null = null;
  onerror: (() => void) | null = null;
  onmessage: ((evt: MessageEvent) => void) | null = null;
  constructor(readonly url: string) {
    FakeSocket.opened.push(this);
  }
  send() {}
  close() {}
}

function serverClose(code: number) {
  act(() => FakeSocket.opened.at(-1)?.onclose?.(new CloseEvent('close', { code, reason: 'moved' })));
}

async function elapse() {
  await act(async () => {
    vi.advanceTimersByTime(AGENT_MOVED_REOPEN_DELAY_MS);
    await Promise.resolve();
  });
}

describe('LXC console after an agent move', () => {
  beforeEach(() => {
    vi.useFakeTimers();
    vi.stubGlobal('WebSocket', FakeSocket);
    FakeSocket.opened = [];
    tickets.issued = 0;
  });
  afterEach(() => {
    vi.useRealTimers();
    vi.unstubAllGlobals();
  });

  async function opened() {
    const container = { id: 'ct-1', environmentId: 'env-1', state: 'running' } as Container;
    const hook = renderHook(() => useConsoleSession(container));
    hook.result.current.screenRef.current = document.createElement('div');
    await act(async () => {
      await hook.result.current.connect('tty');
    });
    return hook;
  }

  it('reopens with a new ticket on the moved close code, and not on an ordinary close', async () => {
    const { result } = await opened();
    serverClose(AGENT_MOVED_CLOSE_CODE);
    expect(result.current.status).toBe('connecting');
    await elapse();
    expect(tickets.issued).toBe(2);
    expect(FakeSocket.opened).toHaveLength(2);

    serverClose(1000);
    await elapse();
    expect(FakeSocket.opened).toHaveLength(2);
    expect(result.current.status).toBe('disconnected');
  });

  it('stops after the bounded number of reopens in a row', async () => {
    const { result } = await opened();
    for (let i = 0; i < AGENT_MOVED_MAX_REOPENS + 2; i++) {
      serverClose(AGENT_MOVED_CLOSE_CODE);
      await elapse();
    }
    expect(FakeSocket.opened).toHaveLength(1 + AGENT_MOVED_MAX_REOPENS);
    expect(result.current.status).toBe('disconnected');
  });
});
