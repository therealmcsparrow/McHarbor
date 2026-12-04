// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

import { act, renderHook } from '@testing-library/react';
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest';
import { AGENT_MOVED_CLOSE_CODE, AGENT_MOVED_MAX_REOPENS, AGENT_MOVED_REOPEN_DELAY_MS } from '@resources/utils/agentMoved';

const rfbs = vi.hoisted(() => ({ list: [] as EventTarget[] }));

vi.mock('@novnc/novnc/lib/rfb.js', () => ({
  default: class FakeRFB extends EventTarget {
    scaleViewport = false;
    resizeSession = false;
    constructor() {
      super();
      rfbs.list.push(this);
    }
    disconnect() {}
  },
}));

const tickets = vi.hoisted(() => ({ issued: 0 }));
vi.mock('./hooks/useVMDevices', () => ({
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

import { consoleSnapshot, startConsole, stopConsole } from './console-sessions';
import { useSerialConsole } from './hooks/useSerialConsole';
import type { VM } from './types';

class FakeSocket extends EventTarget {
  static opened: FakeSocket[] = [];
  static readonly OPEN = 1;
  readyState = 0;
  binaryType = 'blob';
  onopen: (() => void) | null = null;
  onclose: ((evt: CloseEvent) => void) | null = null;
  onerror: (() => void) | null = null;
  onmessage: ((evt: MessageEvent) => void) | null = null;
  constructor(readonly url: string) {
    super();
    FakeSocket.opened.push(this);
  }
  send() {}
  close() {}
  serverClose(code: number, reason: string) {
    const evt = new CloseEvent('close', { code, reason });
    this.dispatchEvent(evt);
    this.onclose?.(evt);
  }
}

beforeEach(() => {
  vi.useFakeTimers();
  vi.stubGlobal('WebSocket', FakeSocket);
  FakeSocket.opened = [];
  rfbs.list = [];
  tickets.issued = 0;
});
afterEach(() => {
  vi.useRealTimers();
  vi.unstubAllGlobals();
});

function serverDisconnect(code: number) {
  const socket = FakeSocket.opened.at(-1);
  const rfb = rfbs.list.at(-1);
  socket?.serverClose(code, 'the agent for env-1 left node node-a');
  rfb?.dispatchEvent(new CustomEvent('disconnect', { detail: { clean: true } }));
}

describe('VNC console after an agent move', () => {
  it('reopens on the moved close code and only then', () => {
    const reopen = vi.fn();
    startConsole('vm-a', 'ws://x/api/compute/console/t1', 1, reopen);
    serverDisconnect(AGENT_MOVED_CLOSE_CODE);
    expect(consoleSnapshot('vm-a').status).toBe('connecting');
    vi.advanceTimersByTime(AGENT_MOVED_REOPEN_DELAY_MS);
    expect(reopen).toHaveBeenCalledTimes(1);

    const other = vi.fn();
    startConsole('vm-b', 'ws://x/api/compute/console/t2', 1, other);
    serverDisconnect(1000);
    vi.advanceTimersByTime(AGENT_MOVED_REOPEN_DELAY_MS);
    expect(other).not.toHaveBeenCalled();
    expect(consoleSnapshot('vm-b').status).toBe('disconnected');
  });

  it('gives up after the bounded number of reopens in a row', () => {
    const reopen = vi.fn(() => startConsole('vm-c', 'ws://x/api/compute/console/again', 1, reopen));
    startConsole('vm-c', 'ws://x/api/compute/console/t1', 1, reopen);
    for (let i = 0; i < AGENT_MOVED_MAX_REOPENS + 2; i++) {
      serverDisconnect(AGENT_MOVED_CLOSE_CODE);
      vi.advanceTimersByTime(AGENT_MOVED_REOPEN_DELAY_MS);
    }
    expect(reopen).toHaveBeenCalledTimes(AGENT_MOVED_MAX_REOPENS);
    expect(consoleSnapshot('vm-c').status).toBe('disconnected');
  });

  it('does not reopen once the operator stopped the console', () => {
    const reopen = vi.fn();
    startConsole('vm-d', 'ws://x/api/compute/console/t1', 1, reopen);
    serverDisconnect(AGENT_MOVED_CLOSE_CODE);
    stopConsole('vm-d');
    vi.advanceTimersByTime(AGENT_MOVED_REOPEN_DELAY_MS);
    expect(reopen).not.toHaveBeenCalled();
  });
});

describe('serial console after an agent move', () => {
  it('asks for a new ticket and reopens on the moved close code', async () => {
    const vm = { id: 'vm-s', environmentId: 'env-1' } as VM;
    const { result } = renderHook(() => useSerialConsole(vm));
    result.current.screenRef.current = document.createElement('div');
    await act(async () => {
      await result.current.connect();
    });
    expect(FakeSocket.opened).toHaveLength(1);
    act(() => FakeSocket.opened[0]?.serverClose(AGENT_MOVED_CLOSE_CODE, 'moved'));
    expect(result.current.status).toBe('connecting');
    await act(async () => {
      vi.advanceTimersByTime(AGENT_MOVED_REOPEN_DELAY_MS);
      await Promise.resolve();
    });
    expect(tickets.issued).toBe(2);
    expect(FakeSocket.opened).toHaveLength(2);

    act(() => FakeSocket.opened[1]?.serverClose(1000, 'guest powered off'));
    expect(result.current.status).toBe('disconnected');
  });
});
