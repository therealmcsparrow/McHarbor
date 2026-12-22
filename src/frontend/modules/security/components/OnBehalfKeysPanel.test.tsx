// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

import { screen, waitFor } from '@testing-library/react';
import userEvent from '@testing-library/user-event';
import { http, HttpResponse } from 'msw';
import { beforeEach, describe, expect, it, vi } from 'vitest';
import { grantPermissions } from '../../../test/permissions';
import { renderWithProviders } from '../../../test/render';
import { server } from '../../../test/server';
import { OnBehalfKeysPanel } from './OnBehalfKeysPanel';

const status = (enabled: boolean, eligible = true) => ({
  enabled,
  eligible,
  enabledBy: enabled ? 'adm' : '',
  enabledAt: enabled ? '2026-12-22T00:00:00Z' : null,
  scopes: ['approvals.decide', 'approvals.view'],
});

describe('OnBehalfKeysPanel', () => {
  const calls = vi.fn();

  beforeEach(() => {
    calls.mockReset();
    grantPermissions(['users.manage', 'api_keys.manage', 'approvals.decide']);
  });

  it('offers Create API key only once the principal is allowed on-behalf keys', async () => {
    server.use(
      http.get('*/api/users/svc-1/api-keys/on-behalf', () => HttpResponse.json({ success: true, data: status(false) })),
    );
    renderWithProviders(<OnBehalfKeysPanel userId="svc-1" />);
    expect(await screen.findByRole('button', { name: 'Allow on-behalf approval keys' })).toBeInTheDocument();
    expect(screen.queryByRole('button', { name: 'Create API key' })).not.toBeInTheDocument();
  });

  it('shows Create API key and Stop for a flagged principal', async () => {
    server.use(
      http.get('*/api/users/svc-1/api-keys/on-behalf', () => HttpResponse.json({ success: true, data: status(true) })),
    );
    renderWithProviders(<OnBehalfKeysPanel userId="svc-1" />);
    expect(await screen.findByRole('button', { name: 'Create API key' })).toBeInTheDocument();
    expect(screen.getByRole('button', { name: 'Stop on-behalf approval keys' })).toBeInTheDocument();
  });

  it('offers nothing for a workload identity principal', async () => {
    server.use(
      http.get('*/api/users/svc-1/api-keys/on-behalf', () =>
        HttpResponse.json({ success: true, data: status(false, false) }),
      ),
    );
    renderWithProviders(<OnBehalfKeysPanel userId="svc-1" />);
    expect(await screen.findByText(/belongs to a workload identity trust policy/)).toBeInTheDocument();
    expect(screen.queryByRole('button')).not.toBeInTheDocument();
  });

  it('steps up with the on-behalf scope before allowing', async () => {
    server.use(
      http.get('*/api/users/svc-1/api-keys/on-behalf', () => HttpResponse.json({ success: true, data: status(false) })),
      http.post('*/api/auth/sudo', async ({ request }) => {
        calls('sudo', await request.json());
        return HttpResponse.json({ success: true, data: { expiresAt: '2026-12-22T00:05:00Z' } });
      }),
      http.put('*/api/users/svc-1/api-keys/on-behalf', () => {
        calls('put');
        return HttpResponse.json({ success: true, data: status(true) });
      }),
    );
    const user = userEvent.setup();
    renderWithProviders(<OnBehalfKeysPanel userId="svc-1" />);
    await user.click(await screen.findByRole('button', { name: 'Allow on-behalf approval keys' }));
    expect(calls).not.toHaveBeenCalledWith('put');
    await user.type(await screen.findByLabelText('Password'), 'hunter2hunter2');
    await user.click(screen.getByRole('button', { name: 'Confirm' }));
    await waitFor(() => expect(calls).toHaveBeenCalledWith('put'));
    expect(calls).toHaveBeenCalledWith('sudo', { scope: 'api_keys.on_behalf', password: 'hunter2hunter2' });
  });

  it('lets an admin without approvals.decide stop on-behalf keys but not create one', async () => {
    grantPermissions(['users.manage', 'api_keys.manage']);
    server.use(
      http.get('*/api/users/svc-1/api-keys/on-behalf', () => HttpResponse.json({ success: true, data: status(true) })),
    );
    renderWithProviders(<OnBehalfKeysPanel userId="svc-1" />);
    expect(await screen.findByRole('button', { name: 'Create API key' })).toBeDisabled();
    expect(screen.getByRole('button', { name: 'Stop on-behalf approval keys' })).toBeEnabled();
  });

  it('is disabled, naming both permissions, without them', async () => {
    grantPermissions(['users.manage']);
    renderWithProviders(<OnBehalfKeysPanel userId="svc-1" />);
    expect(screen.getByRole('button', { name: 'On-behalf approval keys' })).toBeDisabled();
  });
});
