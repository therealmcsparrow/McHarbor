// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

import { QueryClientProvider } from '@tanstack/react-query';
import { renderHook, waitFor } from '@testing-library/react';
import { http, HttpResponse } from 'msw';
import type { ReactNode } from 'react';
import { describe, expect, it } from 'vitest';
import { isAcceptedDeploy } from '@resources/types/stack-hooks';
import { createTestQueryClient } from '../../../test/render';
import { server } from '../../../test/server';
import { useStackAction } from './core';
import type { StackInfo } from './types';

const stack = {
  id: 's1',
  name: 'web',
  status: 'running',
  services: [],
  type: 'managed',
  targetsSelf: false,
} as StackInfo;

async function runAction(action: string) {
  const client = createTestQueryClient();
  const wrapper = ({ children }: { children: ReactNode }) => (
    <QueryClientProvider client={client}>{children}</QueryClientProvider>
  );
  const { result } = renderHook(() => useStackAction(), { wrapper });
  result.current.mutate({ stack, action });
  await waitFor(() => expect(result.current.isSuccess).toBe(true));
  const meta = client.getMutationCache().getAll()[0]?.options.meta as {
    success: (data: unknown, vars: unknown) => string;
  };
  return meta.success(result.current.data, { stack, action });
}

describe('a deploy that waits on its before-deploy hook', () => {
  it('tells the operator it runs in the background instead of reporting the stack started', async () => {
    server.use(
      http.post('*/api/stacks/web/up', () =>
        HttpResponse.json({ success: true, data: { async: true, deployId: 'd1' } }, { status: 202 }),
      ),
    );
    expect(await runAction('up')).toBe(
      'Deploy started. It is waiting on its before-deploy hook; its progress shows on this page.',
    );
  });

  it('keeps the plain message for a deploy answered in the request', async () => {
    server.use(http.post('*/api/stacks/web/up', () => HttpResponse.json({ success: true, data: { success: true } })));
    expect(await runAction('up')).toBe('Stack started');
  });

  it('recognises only the 202 shape', () => {
    expect(isAcceptedDeploy({ async: true, deployId: 'd1' })).toBe(true);
    expect(isAcceptedDeploy({ success: true })).toBe(false);
    expect(isAcceptedDeploy(null)).toBe(false);
  });
});
