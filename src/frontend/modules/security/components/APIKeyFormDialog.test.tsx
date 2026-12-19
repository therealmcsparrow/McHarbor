// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

import { screen, waitFor, within } from '@testing-library/react';
import userEvent from '@testing-library/user-event';
import { http, HttpResponse } from 'msw';
import { beforeEach, describe, expect, it, vi } from 'vitest';
import { grantPermissions } from '../../../test/permissions';
import { renderWithProviders } from '../../../test/render';
import { server } from '../../../test/server';
import { APIKeyFormDialog } from './APIKeyFormDialog';
import type { APIKey } from '../hooks/useAPIKeys';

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

const existing: APIKey = {
  id: 'k1',
  userId: 'u1',
  username: 'carlo',
  name: 'ci',
  keyPrefix: 'mch_abc...',
  scopes: [],
  roles: [{ id: 'r-read', name: 'Read only' }],
  environmentIds: [],
  environmentNames: [],
  allowedCidrs: ['10.0.0.0/8', '2001:db8::/32'],
  parentId: null,
  ephemeral: false,
  expiresAt: null,
  lastUsedAt: null,
  isActive: true,
  createdAt: '2026-01-01T00:00:00Z',
  updatedAt: '2026-01-01T00:00:00Z',
  status: 'active',
  deletedAt: null,
};

async function pickRole(user: ReturnType<typeof userEvent.setup>) {
  await user.click(await screen.findByRole('button', { name: 'Roles' }));
  const roles = await screen.findByRole('listbox', { name: 'Roles' });
  await user.click(within(roles).getByRole('option', { name: /Read only/ }));
  await user.keyboard('{Escape}');
}

describe('APIKeyFormDialog IP allow-list', () => {
  const bodies = vi.fn();

  beforeEach(() => {
    bodies.mockReset();
    grantPermissions(['api_keys.manage']);
    server.use(http.get('*/api/api-keys/options', () => HttpResponse.json({ success: true, data: options })));
  });

  it('sends one entry per line on create', async () => {
    server.use(
      http.post('*/api/api-keys', async ({ request }) => {
        bodies(await request.json());
        return HttpResponse.json({ success: true, data: { ...existing, key: 'mch_x' } }, { status: 201 });
      }),
    );
    const user = userEvent.setup();
    renderWithProviders(
      <APIKeyFormDialog open onOpenChange={() => undefined} existing={null} onCreated={() => undefined} />,
    );
    await user.type(screen.getByLabelText('Name'), 'deploy');
    await pickRole(user);
    await user.type(screen.getByLabelText('IP allow-list'), '203.0.113.0/24{Enter}  2001:db8::1 {Enter}{Enter}');
    await user.click(screen.getByRole('button', { name: 'Create' }));

    await waitFor(() => expect(bodies).toHaveBeenCalledTimes(1));
    expect(bodies).toHaveBeenCalledWith(
      expect.objectContaining({ name: 'deploy', allowedCidrs: ['203.0.113.0/24', '2001:db8::1'] }),
    );
  });

  it('pre-fills the stored list on edit and keeps it in the PATCH', async () => {
    server.use(
      http.patch('*/api/api-keys/k1', async ({ request }) => {
        bodies(await request.json());
        return HttpResponse.json({ success: true, data: existing });
      }),
    );
    const user = userEvent.setup();
    renderWithProviders(
      <APIKeyFormDialog open onOpenChange={() => undefined} existing={existing} onCreated={() => undefined} />,
    );
    expect(screen.getByLabelText('IP allow-list')).toHaveValue('10.0.0.0/8\n2001:db8::/32');
    await user.click(screen.getByRole('button', { name: 'Save' }));

    await waitFor(() => expect(bodies).toHaveBeenCalledTimes(1));
    expect(bodies).toHaveBeenCalledWith(expect.objectContaining({ allowedCidrs: ['10.0.0.0/8', '2001:db8::/32'] }));
  });

  it('refuses more than 32 entries before sending anything', async () => {
    const user = userEvent.setup();
    renderWithProviders(
      <APIKeyFormDialog open onOpenChange={() => undefined} existing={existing} onCreated={() => undefined} />,
    );
    const field = screen.getByLabelText('IP allow-list');
    await user.clear(field);
    await user.click(field);
    await user.paste(Array.from({ length: 33 }, (_, i) => `10.0.${i}.0/24`).join('\n'));

    expect(await screen.findByRole('alert')).toHaveTextContent('An IP allow-list can hold at most 32 entries.');
    expect(screen.getByRole('button', { name: 'Save' })).toBeDisabled();
  });

  it('counts a repeated entry once toward the limit of 32', async () => {
    const user = userEvent.setup();
    renderWithProviders(
      <APIKeyFormDialog open onOpenChange={() => undefined} existing={existing} onCreated={() => undefined} />,
    );
    const field = screen.getByLabelText('IP allow-list');
    await user.clear(field);
    await user.click(field);
    const entries = Array.from({ length: 32 }, (_, i) => `10.0.${i}.0/24`);
    await user.paste([...entries, '10.0.0.0/24'].join('\n'));

    expect(screen.queryByRole('alert')).not.toBeInTheDocument();
    expect(screen.getByRole('button', { name: 'Save' })).toBeEnabled();
  });

  it('warns that 0.0.0.0/0 or ::/0 allows every address', async () => {
    const user = userEvent.setup();
    renderWithProviders(
      <APIKeyFormDialog open onOpenChange={() => undefined} existing={existing} onCreated={() => undefined} />,
    );
    expect(screen.queryByText(/matches every address/)).not.toBeInTheDocument();
    const field = screen.getByLabelText('IP allow-list');
    await user.clear(field);
    await user.type(field, '10.0.0.0/8{Enter}::/0');

    expect(await screen.findByText(/matches every address/)).toBeInTheDocument();
    expect(screen.getByRole('button', { name: 'Save' })).toBeEnabled();
  });

  it('keeps the dialog open when the server refuses an entry', async () => {
    server.use(
      http.patch('*/api/api-keys/k1', () =>
        HttpResponse.json(
          {
            success: false,
            error: 'An IP allow-list entry is not a valid IP address or CIDR',
            code: 'err.api_key.cidr_invalid',
          },
          { status: 400 },
        ),
      ),
    );
    const onOpenChange = vi.fn();
    const user = userEvent.setup();
    renderWithProviders(
      <APIKeyFormDialog open onOpenChange={onOpenChange} existing={existing} onCreated={() => undefined} />,
    );
    const field = screen.getByLabelText('IP allow-list');
    await user.clear(field);
    await user.type(field, 'not-an-ip');
    await user.click(screen.getByRole('button', { name: 'Save' }));

    await waitFor(() => expect(screen.getByRole('button', { name: 'Save' })).toBeEnabled());
    expect(onOpenChange).not.toHaveBeenCalledWith(false);
    expect(screen.getByLabelText('IP allow-list')).toHaveValue('not-an-ip');
  });
});
