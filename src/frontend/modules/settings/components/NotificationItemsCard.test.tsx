// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

import { screen, waitFor } from '@testing-library/react';
import userEvent from '@testing-library/user-event';
import { http, HttpResponse } from 'msw';
import { beforeEach, describe, expect, it } from 'vitest';
import { grantPermissions } from '../../../test/permissions';
import { renderWithProviders } from '../../../test/render';
import { server } from '../../../test/server';
import { NotificationItemsCard } from './NotificationItemsCard';

const policy = {
  areas: [
    {
      key: 'containers',
      items: [
        { key: 'containers.started', action: 'started', enabled: true, userChangeable: true },
        { key: 'containers.deleted', action: 'deleted', enabled: false, userChangeable: true },
      ],
    },
  ],
};

describe('Settings notification items', () => {
  let bodies: unknown[];

  beforeEach(() => {
    bodies = [];
    server.use(
      http.get('*/api/notifications/policy', () => HttpResponse.json({ success: true, data: policy })),
      http.put('*/api/notifications/policy', async ({ request }) => {
        bodies.push(await request.json());
        return HttpResponse.json({ success: true, data: policy });
      }),
    );
  });

  async function open() {
    const user = userEvent.setup();
    renderWithProviders(<NotificationItemsCard />);
    await user.click(await screen.findByRole('button', { name: /Containers/ }));
    return user;
  }

  it('sends the changed item with its userChangeable flag', async () => {
    grantPermissions(['settings.manage']);
    const user = await open();
    await user.click(await screen.findByRole('switch', { name: 'Containers · Started: users may change' }));
    await user.click(screen.getByRole('button', { name: 'Save' }));
    await waitFor(() =>
      expect(bodies).toEqual([{ items: [{ item: 'containers.started', enabled: true, userChangeable: false }] }]),
    );
  });

  it('disables "Users may change" while the item is off', async () => {
    grantPermissions(['settings.manage']);
    await open();
    expect(await screen.findByRole('switch', { name: 'Containers · Deleted: users may change' })).toBeDisabled();
    expect(screen.getByRole('switch', { name: 'Containers · Started: users may change' })).toBeEnabled();
  });

  it('renders every control disabled and names the key when settings.manage is missing', async () => {
    grantPermissions(['settings.view']);
    await open();
    expect(await screen.findByRole('switch', { name: 'Containers · Started: on' })).toBeDisabled();
    expect(screen.getByRole('switch', { name: 'Containers · Started: users may change' })).toBeDisabled();
    expect(screen.getByRole('button', { name: 'Save' })).toBeDisabled();
    expect(screen.getAllByText(/settings\.manage/).length).toBeGreaterThan(0);
  });
});
