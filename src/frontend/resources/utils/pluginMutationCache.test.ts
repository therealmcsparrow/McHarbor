// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

import { QueryClient } from '@tanstack/react-query';
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest';
import { createPluginMutationCache } from './pluginMutationCache';

const host = { success: vi.fn(), error: vi.fn(), info: vi.fn(), warning: vi.fn() };

async function run(meta: Record<string, unknown>, ok = false) {
  const client = new QueryClient({ mutationCache: createPluginMutationCache('test-plugin') });
  await client
    .getMutationCache()
    .build(client, {
      mutationFn: () => (ok ? Promise.resolve('ok') : Promise.reject(new Error('refused'))),
      meta,
    })
    .execute(undefined)
    .catch(() => undefined);
}

describe('createPluginMutationCache', () => {
  beforeEach(() => {
    Object.values(host).forEach((fn) => fn.mockClear());
    (window as Window & { McharborHost?: unknown }).McharborHost = { toast: host };
  });
  afterEach(() => {
    delete (window as Window & { McharborHost?: unknown }).McharborHost;
  });

  it('toasts a failure through the host with the operation named by meta.error', async () => {
    await run({ error: 'Could not do it' });
    expect(host.error).toHaveBeenCalledTimes(1);
    expect(host.error.mock.calls[0]?.[0]).toBe('Could not do it');
  });

  it('raises no failure toast when the plugin renders the failure inline', async () => {
    await run({ error: 'Could not do it', inlineError: true });
    expect(host.error).not.toHaveBeenCalled();
  });

  it('still toasts meta.success when inlineError is set', async () => {
    await run({ success: 'Done', inlineError: true }, true);
    expect(host.success).toHaveBeenCalledWith('Done');
  });
});
