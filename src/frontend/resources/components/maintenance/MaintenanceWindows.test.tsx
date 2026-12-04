// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

import { screen, waitFor, within } from '@testing-library/react';
import userEvent from '@testing-library/user-event';
import { http, HttpResponse } from 'msw';
import { beforeEach, describe, expect, it, vi } from 'vitest';
import { grantPermissions } from '../../../test/permissions';
import { renderWithProviders } from '../../../test/render';
import { server } from '../../../test/server';
import { MaintenanceWindows } from './MaintenanceWindows';

const KEY = 'environments.maintenance';

describe('MaintenanceWindows drain option', () => {
  const posted = vi.fn();

  beforeEach(() => {
    posted.mockReset();
    server.use(
      http.get('*/api/maintenance/env-1/windows', () => HttpResponse.json({ success: true, data: [] })),
      http.post('*/api/maintenance/env-1/windows', async ({ request }) => {
        posted(await request.json());
        return HttpResponse.json({ success: true, data: {} });
      }),
    );
  });

  async function openForm() {
    const user = userEvent.setup();
    renderWithProviders(<MaintenanceWindows envId="env-1" />);
    await user.click(await screen.findByRole('button', { name: 'Add window' }));
    const dialog = await screen.findByRole('dialog');
    await user.type(within(dialog).getByLabelText('Name'), 'weekly');
    return { user, dialog };
  }

  it('sends drain true only when the box is ticked', async () => {
    grantPermissions([KEY]);
    const { user, dialog } = await openForm();
    await user.click(within(dialog).getByRole('checkbox', { name: 'Drain before maintenance' }));
    await user.click(within(dialog).getByRole('button', { name: 'Save window' }));
    await waitFor(() => expect(posted).toHaveBeenCalledTimes(1));
    expect(posted.mock.calls[0]?.[0]).toMatchObject({ name: 'weekly', drain: true });
  });

  it('defaults to no drain', async () => {
    grantPermissions([KEY]);
    const { user, dialog } = await openForm();
    await user.click(within(dialog).getByRole('button', { name: 'Save window' }));
    await waitFor(() => expect(posted).toHaveBeenCalledTimes(1));
    expect(posted.mock.calls[0]?.[0]).toMatchObject({ drain: false });
  });

  it('cannot open the form without environments.maintenance', async () => {
    grantPermissions([]);
    renderWithProviders(<MaintenanceWindows envId="env-1" />);
    const add = await screen.findByRole('button', { name: 'Add window' });
    expect(add).toBeDisabled();
  });
});
