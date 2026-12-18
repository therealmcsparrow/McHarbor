// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

import { QueryClient } from '@tanstack/react-query';
import { beforeEach, describe, expect, it, vi } from 'vitest';
import { createHostMutationCache } from './hostMutationCache';
import { appToast, toastError } from './toast';

vi.mock('./toast', () => ({
  appToast: { success: vi.fn(), info: vi.fn(), error: vi.fn(), warning: vi.fn() },
  toastError: vi.fn(),
}));

async function fail(meta: Record<string, unknown>) {
  const client = new QueryClient({ mutationCache: createHostMutationCache() });
  await client
    .getMutationCache()
    .build(client, { mutationFn: () => Promise.reject(new Error('refused')), meta })
    .execute(undefined)
    .catch(() => undefined);
}

describe('createHostMutationCache', () => {
  beforeEach(() => {
    vi.mocked(toastError).mockClear();
    vi.mocked(appToast.success).mockClear();
  });

  it('toasts a failure with the operation named by meta.error', async () => {
    await fail({ error: 'Could not do it' });
    expect(toastError).toHaveBeenCalledTimes(1);
    expect(vi.mocked(toastError).mock.calls[0]?.[1]).toBe('Could not do it');
  });

  it('raises no failure toast when the caller renders the failure inline', async () => {
    await fail({ error: 'Could not do it', inlineError: true });
    expect(toastError).not.toHaveBeenCalled();
  });

  it('still toasts meta.success', async () => {
    const client = new QueryClient({ mutationCache: createHostMutationCache() });
    await client
      .getMutationCache()
      .build(client, { mutationFn: () => Promise.resolve('ok'), meta: { success: 'Done', inlineError: true } })
      .execute(undefined);
    expect(appToast.success).toHaveBeenCalledWith('Done');
  });
});
