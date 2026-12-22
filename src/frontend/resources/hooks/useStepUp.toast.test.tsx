// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

import { QueryClient, QueryClientProvider } from '@tanstack/react-query';
import { act, renderHook, waitFor } from '@testing-library/react';
import { http, HttpResponse } from 'msw';
import type { ReactNode } from 'react';
import { beforeEach, describe, expect, it, vi } from 'vitest';
import { createHostMutationCache } from '@resources/utils/hostMutationCache';
import { toastError } from '@resources/utils/toast';
import { server } from '../../test/server';
import { useStepUp } from './useSecrets';

vi.mock('@resources/utils/toast', () => ({
  appToast: { success: vi.fn(), info: vi.fn(), error: vi.fn(), warning: vi.fn() },
  toastError: vi.fn(),
}));

function wrapper() {
  const client = new QueryClient({ mutationCache: createHostMutationCache() });
  return ({ children }: { children: ReactNode }) => (
    <QueryClientProvider client={client}>{children}</QueryClientProvider>
  );
}

async function wrongPassword(inline?: boolean) {
  server.use(
    http.post('*/api/auth/sudo', () => HttpResponse.json({ success: false, error: 'Wrong password' }, { status: 401 })),
  );
  const { result } = renderHook(() => (inline === undefined ? useStepUp() : useStepUp(inline)), { wrapper: wrapper() });
  await act(async () => {
    await result.current.mutateAsync({ password: 'nope' }).catch(() => undefined);
  });
  await waitFor(() => expect(result.current.isError).toBe(true));
  return result.current;
}

describe('useStepUp failure surface', () => {
  beforeEach(() => vi.mocked(toastError).mockClear());

  it('raises no toast by default, because the dialogs show the error inline, yet still exposes it', async () => {
    const step = await wrongPassword();
    expect(toastError).not.toHaveBeenCalled();
    expect(step.error?.message).toContain('Wrong password');
  });

  it('toasts when the caller has no inline surface', async () => {
    await wrongPassword(false);
    expect(toastError).toHaveBeenCalledTimes(1);
  });
});
