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
      http.get('*/api/access-review/effective-permissions', () =>
        HttpResponse.json({
          success: true,
          data: {
            userId: 'svc-1',
            username: 'svc-1',
            wildcard: false,
            permissions: [
              { key: 'containers.view', effective: true, authorizeGrant: true, sources: [] },
              { key: 'containers.manage', effective: false, authorizeGrant: false, sources: [] },
            ],
            environmentNames: {},
          },
        }),
      ),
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

  it('offers only what the principal holds, not what the signed-in admin holds', async () => {
    grantPermissions(['users.manage', 'api_keys.manage']);
    // The admin may grant both roles and both permissions; the principal holds only the read role.
    server.use(
      http.get('*/api/api-keys/options', () =>
        HttpResponse.json({
          success: true,
          data: {
            ...options,
            roles: [
              ...options.roles,
              {
                id: 'r-admin',
                name: 'Container admin',
                description: '',
                permissions: ['containers.manage'],
                grantable: true,
              },
            ],
            permissions: ['containers.view', 'containers.manage'],
          },
        }),
      ),
    );
    const user = userEvent.setup();
    renderWithProviders(<ServicePrincipalKeyAction userId="svc-1" />);

    await user.click(screen.getByRole('button', { name: 'Create API key' }));
    await user.click(await screen.findByRole('button', { name: 'Roles' }));
    const roles = await screen.findByRole('listbox', { name: 'Roles' });
    await waitFor(() => expect(within(roles).getByRole('option', { name: /Container admin/ })).toBeDisabled());
    expect(within(roles).getByRole('option', { name: /Read only/ })).toBeEnabled();
  });

  it('offers the admin options with a hint when the principal permissions cannot be read', async () => {
    grantPermissions(['users.manage', 'api_keys.manage']);
    server.use(
      http.get('*/api/access-review/effective-permissions', () =>
        HttpResponse.json({ success: false, error: 'forbidden' }, { status: 403 }),
      ),
      http.get('*/api/api-keys/options', () =>
        HttpResponse.json({
          success: true,
          data: {
            ...options,
            roles: [
              ...options.roles,
              {
                id: 'r-admin',
                name: 'Container admin',
                description: '',
                permissions: ['containers.manage'],
                grantable: true,
              },
            ],
          },
        }),
      ),
    );
    const user = userEvent.setup();
    renderWithProviders(<ServicePrincipalKeyAction userId="svc-1" />);

    await user.click(screen.getByRole('button', { name: 'Create API key' }));
    expect(await screen.findByText(/checks the key against the service principal/)).toBeInTheDocument();
    await user.click(await screen.findByRole('button', { name: 'Roles' }));
    const roles = await screen.findByRole('listbox', { name: 'Roles' });
    expect(within(roles).getByRole('option', { name: /Container admin/ })).toBeEnabled();
    expect(within(roles).getByRole('option', { name: /Read only/ })).toBeEnabled();
  });

  it('shows no hint when the principal permissions were read', async () => {
    grantPermissions(['users.manage', 'api_keys.manage']);
    const user = userEvent.setup();
    renderWithProviders(<ServicePrincipalKeyAction userId="svc-1" />);
    await user.click(screen.getByRole('button', { name: 'Create API key' }));
    await user.click(await screen.findByRole('button', { name: 'Roles' }));
    await screen.findByRole('listbox', { name: 'Roles' });
    expect(screen.queryByText(/checks the key against the service principal/)).not.toBeInTheDocument();
  });

  it('names both required permissions in the tooltip when the button is disabled', async () => {
    grantPermissions(['users.manage']);
    const user = userEvent.setup();
    renderWithProviders(<ServicePrincipalKeyAction userId="svc-1" />);
    const button = screen.getByRole('button', { name: 'Create API key' });
    expect(button).toBeDisabled();
    await user.hover(button.parentElement as HTMLElement);
    const tips = await screen.findAllByText(/users\.manage/);
    expect(tips.some((el) => /api_keys\.manage/.test(el.textContent ?? ''))).toBe(true);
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
