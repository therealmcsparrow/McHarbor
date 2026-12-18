// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

import { QueryClient, QueryClientProvider } from '@tanstack/react-query';
import { act, renderHook } from '@testing-library/react';
import { http, HttpResponse } from 'msw';
import type { PropsWithChildren } from 'react';
import { beforeEach, describe, expect, it, vi } from 'vitest';
import { createHostMutationCache } from '@resources/utils/hostMutationCache';
import { useErrorDetails } from '@resources/stores/errorDetails';
import { appToast } from '@resources/utils/toast';
import { server } from '../../test/server';
import { usePruneImages } from './useImages';

vi.mock('@resources/utils/toast', () => ({
  appToast: { success: vi.fn(), info: vi.fn(), error: vi.fn(), warning: vi.fn() },
  toastError: vi.fn(),
}));

function wrapper({ children }: PropsWithChildren) {
  const client = new QueryClient({
    mutationCache: createHostMutationCache(),
    defaultOptions: { mutations: { retry: false } },
  });
  return <QueryClientProvider client={client}>{children}</QueryClientProvider>;
}

function prune(data: Record<string, unknown>) {
  server.use(http.post('*/api/images/prune', () => HttpResponse.json({ success: true, data })));
}

describe('usePruneImages toasts', () => {
  beforeEach(() => {
    vi.mocked(appToast.success).mockClear();
    vi.mocked(appToast.warning).mockClear();
  });

  it('shows only the success toast when nothing was refused', async () => {
    prune({ candidates: [] });
    const { result } = renderHook(() => usePruneImages(), { wrapper });
    await act(async () => {
      await result.current.mutateAsync(undefined);
    });
    expect(appToast.success).toHaveBeenCalledTimes(1);
    expect(appToast.warning).not.toHaveBeenCalled();
  });

  it('shows one warning, and no success toast, when some images were refused', async () => {
    prune({ candidates: [], errors: ['app:1: conflict: image has dependent child images'] });
    const { result } = renderHook(() => usePruneImages(), { wrapper });
    await act(async () => {
      await result.current.mutateAsync(undefined);
    });
    expect(appToast.success).not.toHaveBeenCalled();
    expect(appToast.warning).toHaveBeenCalledTimes(1);
  });

  it('names the operation "Prune images" in the refusal details', async () => {
    prune({ candidates: [], errors: ['app:1: conflict'] });
    const { result } = renderHook(() => usePruneImages(), { wrapper });
    await act(async () => {
      await result.current.mutateAsync(undefined);
    });
    const options = vi.mocked(appToast.warning).mock.calls[0]?.[1] as unknown as { action: { onClick: () => void } };
    act(() => options.action.onClick());
    const shown = useErrorDetails.getState();
    expect(JSON.stringify(shown)).toContain('Prune images');
  });
});
