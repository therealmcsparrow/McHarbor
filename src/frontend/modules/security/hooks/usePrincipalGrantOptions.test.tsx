// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

import { QueryClientProvider } from '@tanstack/react-query';
import { renderHook, waitFor } from '@testing-library/react';
import { http, HttpResponse } from 'msw';
import type { ReactNode } from 'react';
import { describe, expect, it } from 'vitest';
import { createTestQueryClient } from '../../../test/render';
import { server } from '../../../test/server';
import { usePrincipalGrantOptions } from './usePrincipalGrantOptions';

const options = {
  roles: [
    { id: 'r-read', name: 'Read only', description: '', permissions: ['containers.view'], grantable: true },
    { id: 'r-admin', name: 'Container admin', description: '', permissions: ['containers.manage'], grantable: true },
  ],
  environments: [],
  permissions: ['containers.view', 'containers.manage', 'stacks.view'],
  wildcard: true,
};

type Source = { kind: string; roleId: string; via: 'user' | 'group'; groupId?: string; environmentId?: string };

function explained(key: string, effective: boolean, sources: Source[] = []) {
  return { key, effective, authorizeGrant: effective, sources };
}

function effectiveBody(permissions: ReturnType<typeof explained>[], wildcard = false) {
  return { success: true, data: { userId: 'svc-1', username: 'svc-1', wildcard, permissions, environmentNames: {} } };
}

function wrapper({ children }: { children: ReactNode }) {
  return <QueryClientProvider client={createTestQueryClient()}>{children}</QueryClientProvider>;
}

function mount(principalId: string | undefined = 'svc-1') {
  server.use(http.get('*/api/api-keys/options', () => HttpResponse.json({ success: true, data: options })));
  return renderHook(() => usePrincipalGrantOptions(true, principalId), { wrapper });
}

describe('usePrincipalGrantOptions', () => {
  it('keeps only the individual permissions the principal holds', async () => {
    server.use(
      http.get('*/api/access-review/effective-permissions', () =>
        HttpResponse.json(
          effectiveBody([
            explained('containers.view', true, [{ kind: 'role', roleId: 'r-read', via: 'user' }]),
            explained('containers.manage', false),
            explained('stacks.view', false),
          ]),
        ),
      ),
    );
    const { result } = mount();
    await waitFor(() => expect(result.current.data).toBeDefined());
    expect(result.current.data?.permissions).toEqual(['containers.view']);
    expect(result.current.data?.wildcard).toBe(false);
  });

  it('does not count a role held only on an environment as a global one', async () => {
    server.use(
      http.get('*/api/access-review/effective-permissions', () =>
        HttpResponse.json(
          effectiveBody([
            explained('containers.view', true, [{ kind: 'role', roleId: 'r-read', via: 'user' }]),
            explained('containers.manage', false, [
              { kind: 'role', roleId: 'r-admin', via: 'user', environmentId: 'env-1' },
            ]),
          ]),
        ),
      ),
    );
    const { result } = mount();
    await waitFor(() => expect(result.current.data).toBeDefined());
    const roles = Object.fromEntries((result.current.data?.roles ?? []).map((r) => [r.id, r.grantable]));
    expect(roles).toEqual({ 'r-read': true, 'r-admin': false });
    expect(result.current.data?.permissions).not.toContain('containers.manage');
  });

  it('counts a role the principal gets through a group', async () => {
    server.use(
      http.get('*/api/users/svc-1/roles', () => HttpResponse.json({ success: true, data: [] })),
      http.get('*/api/access-review/effective-permissions', () =>
        HttpResponse.json(
          effectiveBody([
            explained('containers.view', true, [{ kind: 'role', roleId: 'r-read', via: 'group', groupId: 'g1' }]),
            explained('containers.manage', false),
          ]),
        ),
      ),
    );
    const { result } = mount();
    await waitFor(() => expect(result.current.data).toBeDefined());
    const roles = Object.fromEntries((result.current.data?.roles ?? []).map((r) => [r.id, r.grantable]));
    expect(roles).toEqual({ 'r-read': true, 'r-admin': false });
    expect(result.current.unverified).toBe(false);
  });

  it('falls back to the signed-in admin options, flagged unverified, when the lookup is refused', async () => {
    server.use(
      http.get('*/api/access-review/effective-permissions', () =>
        HttpResponse.json({ success: false, error: 'forbidden' }, { status: 403 }),
      ),
    );
    const { result } = mount();
    await waitFor(() => expect(result.current.isLoading).toBe(false));
    expect(result.current.data).toEqual(options);
    expect(result.current.unverified).toBe(true);
  });

  it('falls back when the answer carries no permission list', async () => {
    server.use(
      http.get('*/api/access-review/effective-permissions', () =>
        HttpResponse.json({ success: true, data: { userId: 'svc-1', username: 'svc-1' } }),
      ),
    );
    const { result } = mount();
    await waitFor(() => expect(result.current.isLoading).toBe(false));
    expect(result.current.data).toEqual(options);
    expect(result.current.unverified).toBe(true);
  });

  it('leaves the options untouched and verified when there is no principal', async () => {
    const { result } = mount('');
    await waitFor(() => expect(result.current.data).toBeDefined());
    expect(result.current.data).toEqual(options);
    expect(result.current.unverified).toBe(false);
  });
});
