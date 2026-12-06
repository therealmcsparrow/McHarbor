// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

import { renderHook, waitFor } from '@testing-library/react';
import { http, HttpResponse } from 'msw';
import type { ReactNode } from 'react';
import { QueryClientProvider } from '@tanstack/react-query';
import { describe, expect, it } from 'vitest';
import { createTestQueryClient } from '../../test/render';
import { server } from '../../test/server';
import { dataRootPreview, useDataRoot } from './useDataRoot';

function wrapper({ children }: { children: ReactNode }) {
  return <QueryClientProvider client={createTestQueryClient()}>{children}</QueryClientProvider>;
}

describe('useDataRoot', () => {
  it('reads the root of the environment', async () => {
    server.use(
      http.get('*/api/data-root/env-1', () =>
        HttpResponse.json({ success: true, data: { dataRoot: '/srv/data', graceHours: 24 } }),
      ),
    );
    const { result } = renderHook(() => useDataRoot('env-1'), { wrapper });
    await waitFor(() => expect(result.current.data?.dataRoot).toBe('/srv/data'));
  });

  it('surfaces the server refusal instead of an empty root', async () => {
    server.use(
      http.get('*/api/data-root/env-1', () =>
        HttpResponse.json({ success: false, error: 'No access', code: 'err.forbidden' }, { status: 403 }),
      ),
    );
    const { result } = renderHook(() => useDataRoot('env-1'), { wrapper });
    await waitFor(() => expect(result.current.isError).toBe(true));
    expect(result.current.error?.message).toContain('No access');
  });

  it('asks nothing without an environment id', () => {
    const { result } = renderHook(() => useDataRoot(''), { wrapper });
    expect(result.current.fetchStatus).toBe('idle');
  });
});

describe('dataRootPreview', () => {
  it('joins the root, the workload and the sub path with single slashes', () => {
    expect(dataRootPreview('/srv/data/', 'web', '/config/')).toBe('/srv/data/web/config');
  });

  it('leaves out an empty sub path', () => {
    expect(dataRootPreview('/srv/data', 'web')).toBe('/srv/data/web');
  });
});
