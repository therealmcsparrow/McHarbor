// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

import { act, renderHook } from '@testing-library/react';
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest';
import { AGENT_MOVED_CLOSE_CODE, AGENT_MOVED_MAX_REOPENS, AGENT_MOVED_REOPEN_DELAY_MS } from '@resources/utils/agentMoved';

type OpenOptions = { onConnected: () => void; onClosed?: (code: number) => void };
const spice = vi.hoisted(() => ({ opens: [] as unknown[], stops: 0 }));
const tickets = vi.hoisted(() => ({ issued: 0 }));

vi.mock('./spice-session', () => ({
  SPICE_CHANNELS: 8,
  openSpice: async (options: unknown) => {
    spice.opens.push(options);
    return { stop: () => (spice.stops += 1), sendKeys: () => true, resize: () => true };
  },
}));
vi.mock('./hooks/useVMDevices', () => ({
  useConsoleTicket: () => ({
    mutateAsync: async () => {
      tickets.issued += 1;
      return { ticket: `t${tickets.issued}`, viewers: 1 };
    },
  }),
}));

import { useSpiceConsole } from './hooks/useSpiceConsole';
import type { VM } from './types';

const vm = { id: 'vm-p', environmentId: 'env-1' } as VM;
const last = () => spice.opens.at(-1) as OpenOptions;

async function mountConnected() {
  const hook = renderHook(() => useSpiceConsole(vm, 'fit' as never, false));
  hook.result.current.screenRef.current = document.createElement('div');
  await act(async () => {
    await hook.result.current.connect();
  });
  act(() => last().onConnected());
  return hook;
}

beforeEach(() => {
  vi.useFakeTimers();
  spice.opens = [];
  spice.stops = 0;
  tickets.issued = 0;
});
afterEach(() => vi.useRealTimers());

describe('SPICE console after an agent move', () => {
  it('asks for a new ticket and reopens on the moved close code, and only then', async () => {
    const { result } = await mountConnected();
    act(() => last().onClosed?.(AGENT_MOVED_CLOSE_CODE));
    expect(result.current.status).toBe('connecting');
    await act(async () => {
      vi.advanceTimersByTime(AGENT_MOVED_REOPEN_DELAY_MS);
      await Promise.resolve();
    });
    expect(tickets.issued).toBe(2);
    expect(spice.opens).toHaveLength(2);

    act(() => last().onClosed?.(1000));
    await act(async () => {
      vi.advanceTimersByTime(AGENT_MOVED_REOPEN_DELAY_MS);
    });
    expect(spice.opens).toHaveLength(2);
  });

  it('gives up after the bounded number of reopens in a row', async () => {
    await mountConnected();
    for (let i = 0; i < AGENT_MOVED_MAX_REOPENS + 2; i++) {
      act(() => last().onClosed?.(AGENT_MOVED_CLOSE_CODE));
      await act(async () => {
        vi.advanceTimersByTime(AGENT_MOVED_REOPEN_DELAY_MS);
        await Promise.resolve();
      });
    }
    expect(spice.opens).toHaveLength(1 + AGENT_MOVED_MAX_REOPENS);
  });

  it('does not reopen once the operator disconnected', async () => {
    const { result } = await mountConnected();
    act(() => last().onClosed?.(AGENT_MOVED_CLOSE_CODE));
    act(() => result.current.disconnect());
    await act(async () => {
      vi.advanceTimersByTime(AGENT_MOVED_REOPEN_DELAY_MS);
    });
    expect(spice.opens).toHaveLength(1);
  });
});
