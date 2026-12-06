// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

import { QueryClientProvider } from '@tanstack/react-query';
import { renderHook, waitFor } from '@testing-library/react';
import { http, HttpResponse } from 'msw';
import type { ReactNode } from 'react';
import { describe, expect, it, vi } from 'vitest';
import { createTestQueryClient } from '../../../test/render';
import { server } from '../../../test/server';
import { useCreateContainer } from './useCreateContainer';

function wrapper({ children }: { children: ReactNode }) {
  return <QueryClientProvider client={createTestQueryClient()}>{children}</QueryClientProvider>;
}

describe('useCreateContainer data-root default binds', () => {
  it('puts defaultBinds in the request body next to the explicit binds', async () => {
    const bodies = vi.fn();
    server.use(
      http.post('*/api/containers', async ({ request }) => {
        bodies(await request.json());
        return HttpResponse.json({ success: true, data: { id: 'c1' } });
      }),
    );
    const { result } = renderHook(() => useCreateContainer(), { wrapper });
    result.current.mutate({
      name: 'web',
      image: 'nginx',
      volumes: [{ host: '/mnt/media', container: '/media', mode: 'ro' }],
      defaultBinds: [{ sub: 'config', target: '/config' }],
    });
    await waitFor(() => expect(bodies).toHaveBeenCalledTimes(1));
    expect(bodies.mock.calls[0]?.[0]).toMatchObject({
      defaultBinds: [{ sub: 'config', target: '/config' }],
      hostConfig: { Binds: ['/mnt/media:/media:ro'] },
    });
  });

  it('leaves defaultBinds out of the body when there are none', async () => {
    const bodies = vi.fn();
    server.use(
      http.post('*/api/containers', async ({ request }) => {
        bodies(await request.json());
        return HttpResponse.json({ success: true, data: { id: 'c1' } });
      }),
    );
    const { result } = renderHook(() => useCreateContainer(), { wrapper });
    result.current.mutate({ name: 'web', image: 'nginx' });
    await waitFor(() => expect(bodies).toHaveBeenCalledTimes(1));
    expect(bodies.mock.calls[0]?.[0]).not.toHaveProperty('defaultBinds');
  });
});
