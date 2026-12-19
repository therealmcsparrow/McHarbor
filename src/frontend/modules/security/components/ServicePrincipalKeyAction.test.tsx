// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

import { screen, waitFor, within } from '@testing-library/react';
import userEvent from '@testing-library/user-event';
import { http, HttpResponse } from 'msw';
import { beforeEach, describe, expect, it, vi } from 'vitest';
import { grantPermissions } from '../../../test/permissions';
import { renderWithProviders } from '../../../test/render';
import { server } from '../../../test/server';
import { ServicePrincipalKeyAction } from './ServicePrincipalKeyAction';
import { UserAccountActions } from './UserAccountActions';
import type { UserItem } from '@resources/hooks/useUsers';

class NoopResizeObserver {
  observe() {}
  unobserve() {}
  disconnect() {}
}
globalThis.ResizeObserver ??= NoopResizeObserver;

const options = {
  roles: [{ id: 'r-read', name: 'Read only', description: '', permissions: ['containers.view'], grantable: true }],
  environments: [],
  permissions: ['containers.view'],
  wildcard: false,
};

const created = {
  id: 'k1',
  userId: 'svc-1',
  username: 'svc-1',
  name: 'home-assistant',
  keyPrefix: 'mch_abc...',
  scopes: [],
  roles: [{ id: 'r-read', name: 'Read only' }],
  environmentIds: [],
  environmentNames: [],
  allowedCidrs: [],
  parentId: null,
  ephemeral: false,
  expiresAt: null,
  lastUsedAt: null,
  isActive: true,
  createdAt: '2026-01-01T00:00:00Z',
  updatedAt: '2026-01-01T00:00:00Z',
  status: 'active',
  deletedAt: null,
  key: 'mch_the-one-time-secret',
};

async function pickRole(user: ReturnType<typeof userEvent.setup>) {
  await user.click(await screen.findByRole('button', { name: 'Roles' }));
  const roles = await screen.findByRole('listbox', { name: 'Roles' });
  await user.click(within(roles).getByRole('option', { name: /Read only/ }));
  await user.keyboard('{Escape}');
}

describe('ServicePrincipalKeyAction', () => {
  const bodies = vi.fn();
  const ownRoute = vi.fn();

  beforeEach(() => {
    bodies.mockReset();
    ownRoute.mockReset();
    server.use(
      http.get('*/api/api-keys/options', () => HttpResponse.json({ success: true, data: options })),
      http.post('*/api/api-keys', () => {
        ownRoute();
        return HttpResponse.json({ success: true, data: created }, { status: 201 });
      }),
      http.post('*/api/users/svc-1/api-keys', async ({ request }) => {
        bodies(await request.json());
        return HttpResponse.json({ success: true, data: created }, { status: 201 });
      }),
    );
  });

  it('creates the key through the principal route and shows the secret once', async () => {
    grantPermissions(['users.manage', 'api_keys.manage']);
    const user = userEvent.setup();
    renderWithProviders(<ServicePrincipalKeyAction userId="svc-1" />);

    await user.click(screen.getByRole('button', { name: 'Create API key' }));
    await user.type(await screen.findByLabelText('Name'), 'home-assistant');
    await pickRole(user);
    await user.click(screen.getByRole('button', { name: 'Create' }));

    expect(await screen.findByText('mch_the-one-time-secret')).toBeInTheDocument();
    expect(bodies).toHaveBeenCalledTimes(1);
    expect(bodies.mock.calls[0]?.[0]).toMatchObject({ name: 'home-assistant', roleIds: ['r-read'] });
    expect(ownRoute).not.toHaveBeenCalled();

    // Closing the token dialog drops the secret from the page.
    const closers = screen.getAllByRole('button', { name: 'Close' });
    await user.click(closers[closers.length - 1] as HTMLElement);
    await waitFor(() => expect(screen.queryByText('mch_the-one-time-secret')).not.toBeInTheDocument());
  });

  it('is disabled without api_keys.manage, since the route needs both grants', () => {
    grantPermissions(['users.manage']);
    renderWithProviders(<ServicePrincipalKeyAction userId="svc-1" />);
    expect(screen.getByRole('button', { name: 'Create API key' })).toBeDisabled();
  });

  it('is disabled without users.manage', () => {
    grantPermissions(['api_keys.manage']);
    renderWithProviders(<ServicePrincipalKeyAction userId="svc-1" />);
    expect(screen.getByRole('button', { name: 'Create API key' })).toBeDisabled();
  });
});

describe('UserAccountActions API key button', () => {
  const person = { id: 'u1', username: 'carlo', isActive: true, kind: 'user' } as unknown as UserItem;
  const service = { id: 'svc-1', username: 'svc-1', isActive: true, kind: 'service' } as unknown as UserItem;

  beforeEach(() => grantPermissions(['users.manage', 'api_keys.manage']));

  it('shows the button for a service principal only', () => {
    const { unmount } = renderWithProviders(<UserAccountActions user={service} />);
    expect(screen.getByRole('button', { name: 'Create API key' })).toBeInTheDocument();
    unmount();

    renderWithProviders(<UserAccountActions user={person} />);
    expect(screen.queryByRole('button', { name: 'Create API key' })).not.toBeInTheDocument();
  });
});
