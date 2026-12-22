// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

import { QueryClient, QueryClientProvider } from '@tanstack/react-query';
import { act, renderHook, waitFor } from '@testing-library/react';
import { http, HttpResponse } from 'msw';
import type { ReactNode } from 'react';
import { describe, expect, it } from 'vitest';
import { useRestoreContainerBackup } from './containerBackups/restoreMutations';
import { useSealedFileContent, useSetBackupKey } from './useSealedSecrets';
import { server } from '../../test/server';

// A settled mutation keeps its variables and result in the MutationCache for gcTime (5 minutes by
// default); these three carry sealed plaintext or a backup passphrase, so they must not linger.
function newClient() {
  return new QueryClient();
}

async function settlesAndLeaves(
  run: (wrapper: (p: { children: ReactNode }) => ReactNode) => () => void,
  client: QueryClient,
) {
  const unmount = run(({ children }) => <QueryClientProvider client={client}>{children}</QueryClientProvider>);
  await waitFor(() =>
    expect(
      client
        .getMutationCache()
        .getAll()
        .every((m) => m.state.status === 'success'),
    ).toBe(true),
  );
  expect(
    client
      .getMutationCache()
      .getAll()
      .map((m) => m.options.gcTime),
  ).toEqual([0]);
  unmount();
  await waitFor(() => expect(client.getMutationCache().getAll()).toHaveLength(0));
}

describe('sealed mutations keep nothing in the MutationCache', () => {
  it('useSealedFileContent', async () => {
    server.use(
      http.get('*/api/secrets/sealed/o1/content', () =>
        HttpResponse.json({ success: true, data: { path: 'db', content: 'PLAINTEXT' } }),
      ),
    );
    const client = newClient();
    await settlesAndLeaves((wrapper) => {
      const { result, unmount } = renderHook(() => useSealedFileContent('o1', 'env1'), { wrapper });
      act(() => result.current.mutate('db'));
      return unmount;
    }, client);
  });

  it('useSetBackupKey', async () => {
    server.use(
      http.put('*/api/secrets/backup-key', () => HttpResponse.json({ success: true, data: { keyId: 'bk_a' } })),
    );
    const client = newClient();
    await settlesAndLeaves((wrapper) => {
      const { result, unmount } = renderHook(() => useSetBackupKey(), { wrapper });
      act(() => result.current.mutate({ passphrase: 'correct horse battery staple' }));
      return unmount;
    }, client);
  });

  it('useRestoreContainerBackup', async () => {
    server.use(
      http.post('*/api/container-backups/runs/r1/restore', () =>
        HttpResponse.json({ success: true, data: { id: 'r2', status: 'running' } }),
      ),
    );
    const client = newClient();
    await settlesAndLeaves((wrapper) => {
      const { result, unmount } = renderHook(() => useRestoreContainerBackup('c1'), { wrapper });
      act(() => result.current.mutate({ id: 'r1', restoreItems: [], sealedPassphrase: 'typed passphrase' }));
      return unmount;
    }, client);
  });
});
