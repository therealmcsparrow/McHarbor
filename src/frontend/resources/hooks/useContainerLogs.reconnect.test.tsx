// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

import type { ReactNode } from 'react';
import { act, renderHook } from '@testing-library/react';
import { QueryClient, QueryClientProvider } from '@tanstack/react-query';
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest';

vi.mock('@resources/stores/environment', () => ({
  useEnvironmentStore: (select: (state: { currentId: string }) => unknown) => select({ currentId: 'env-1' }),
}));

import { useContainerLogs } from './useContainerLogs';

type Listener = (evt: MessageEvent) => void;

class FakeEventSource {
  static opened: FakeEventSource[] = [];
  readonly url: string;
  onerror: (() => void) | null = null;
  closed = false;
  private listeners = new Map<string, Listener[]>();
  constructor(url: string) {
    this.url = url;
    FakeEventSource.opened.push(this);
  }
  addEventListener(type: string, listener: Listener) {
    this.listeners.set(type, [...(this.listeners.get(type) ?? []), listener]);
  }
  close() {
    this.closed = true;
  }
  emit(type: string, data: string, lastEventId = '') {
    for (const listener of this.listeners.get(type) ?? []) {
      listener(new MessageEvent(type, { data, lastEventId }));
    }
  }
}

function wrapper({ children }: { children: ReactNode }) {
  const client = new QueryClient({ defaultOptions: { queries: { retry: false } } });
  return <QueryClientProvider client={client}>{children}</QueryClientProvider>;
}

function record(id: string, message: string) {
  return JSON.stringify({ id, timestamp: '2026-12-04T06:00:01Z', stream: 'stdout', message, truncated: false });
}

describe('useContainerLogs follow across an agent move', () => {
  beforeEach(() => {
    FakeEventSource.opened = [];
    vi.useFakeTimers();
    vi.stubGlobal('EventSource', FakeEventSource);
  });
  afterEach(() => {
    vi.useRealTimers();
    vi.unstubAllGlobals();
  });

  it('reopens from the last record when the stream fails because the agent moved', () => {
    const { result } = renderHook(() => useContainerLogs('c1', 500, true), { wrapper });
    const first = FakeEventSource.opened[0];
    expect(first).toBeDefined();
    act(() => {
      first?.emit('connected', '{}');
      first?.emit('log', record('cursor-2', 'second'), 'cursor-2');
    });
    act(() => {
      first?.emit('stream-error', JSON.stringify({ code: 'logs_failed', retryable: true }));
      first?.emit('end', JSON.stringify({ reason: 'failed', cursor: 'cursor-2' }));
    });
    expect(first?.closed).toBe(true);
    expect(result.current.connectionState).toBe('reconnecting');

    act(() => {
      vi.advanceTimersByTime(1000);
    });
    const second = FakeEventSource.opened[1];
    expect(second, 'the hook must open a new stream instead of ending').toBeDefined();
    expect(new URL(second?.url ?? '', 'http://x').searchParams.get('cursor')).toBe('cursor-2');
  });

  it('reopens when the session deadline ends the stream', () => {
    renderHook(() => useContainerLogs('c1', 500, true), { wrapper });
    const first = FakeEventSource.opened[0];
    act(() => {
      first?.emit('end', JSON.stringify({ reason: 'session_limit', cursor: '' }));
    });
    act(() => {
      vi.advanceTimersByTime(1000);
    });
    expect(FakeEventSource.opened).toHaveLength(2);
  });
});
