// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

import { QueryClient, QueryClientProvider } from '@tanstack/react-query';
import { act, renderHook, waitFor } from '@testing-library/react';
import { http, HttpResponse } from 'msw';
import type { ReactNode } from 'react';
import { beforeEach, describe, expect, it, vi } from 'vitest';
import type { ContainerBackupRun } from '@resources/hooks/useContainerBackups';
import { grantPermissions } from '../../../test/permissions';
import { server } from '../../../test/server';
import { useRestoreRunState } from './useRestoreRunState';

const run = {
  id: 'r1',
  operation: 'backup',
  containerId: 'c1',
  environmentId: 'e1',
  status: 'completed',
} as unknown as ContainerBackupRun;

const item = (key: string, extra: Record<string, unknown> = {}) => ({
  key,
  type: 'mount',
  label: key,
  description: '',
  default: true,
  required: false,
  ...extra,
});

function setup() {
  const posts = vi.fn();
  server.use(
    http.post('*/api/container-backups/runs/r1/restore-options', () =>
      HttpResponse.json({
        success: true,
        data: {
          runId: 'r1',
          items: [
            item('filesystem', { type: 'filesystem' }),
            item('mount:/data'),
            item('mount:/run/secrets', { sealed: true, keyId: 'bk-1', keyStored: false }),
          ],
        },
      }),
    ),
    http.post('*/api/container-backups/runs/r1/restore', async ({ request }) => {
      posts(await request.json());
      return HttpResponse.json({ success: true, data: { ...run, id: 'r2', operation: 'restore' } });
    }),
  );
  const client = new QueryClient({ defaultOptions: { queries: { retry: false }, mutations: { retry: false } } });
  const wrapper = ({ children }: { children: ReactNode }) => (
    <QueryClientProvider client={client}>{children}</QueryClientProvider>
  );
  const view = renderHook(() => useRestoreRunState(run, 'c1', () => {}), { wrapper });
  return { posts, view };
}

describe('useRestoreRunState with a sealed mount', () => {
  beforeEach(() => grantPermissions(['restore.view']));

  it('sends the typed passphrase and keeps the sealed mount out of the layer cards', async () => {
    const { posts, view } = setup();
    await waitFor(() => expect(view.result.current.sealedItems).toHaveLength(1), { timeout: 4000 });
    expect(view.result.current.mountItems.map((m) => m.key)).toEqual(['mount:/data']);

    act(() => view.result.current.setSealedPassphrase('old phrase 123'));
    act(() => view.result.current.startRestore());

    await waitFor(() => expect(posts).toHaveBeenCalledTimes(1), { timeout: 4000 });
    expect(posts.mock.calls[0]?.[0]).toMatchObject({ sealedPassphrase: 'old phrase 123', restoreItems: [] });
    expect(posts.mock.calls[0]?.[0]).not.toHaveProperty('skipSealed');
  });

  it('skipping sends skipSealed and never the passphrase, and drops the sealed key from a partial restore', async () => {
    const { posts, view } = setup();
    await waitFor(() => expect(view.result.current.sealedItems).toHaveLength(1), { timeout: 4000 });

    act(() => view.result.current.setSealedPassphrase('old phrase 123'));
    act(() => view.result.current.setSkipSealed(true));
    act(() => view.result.current.setModeFor('mount:/data', 'off'));
    act(() => view.result.current.startRestore());

    await waitFor(() => expect(posts).toHaveBeenCalledTimes(1), { timeout: 4000 });
    const body = posts.mock.calls[0]?.[0] as Record<string, unknown>;
    expect(body.skipSealed).toBe(true);
    expect(body).not.toHaveProperty('sealedPassphrase');
    expect(body.restoreItems).not.toContain('mount:/run/secrets');
  });

  it('wipes the passphrase and the skip choice when the dialog closes', async () => {
    const { view } = setup();
    await waitFor(() => expect(view.result.current.sealedItems).toHaveLength(1), { timeout: 4000 });
    act(() => view.result.current.setSealedPassphrase('old phrase 123'));
    act(() => view.result.current.setSkipSealed(true));

    act(() => view.result.current.closeRestoreDialog());

    expect(view.result.current.sealedPassphrase).toBe('');
    expect(view.result.current.skipSealed).toBe(false);
  });
});
