// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

import { screen, waitFor } from '@testing-library/react';
import userEvent from '@testing-library/user-event';
import { http, HttpResponse } from 'msw';
import { beforeEach, describe, expect, it } from 'vitest';
import { renderWithProviders } from '../../../test/render';
import { server } from '../../../test/server';
import { NotificationPreferencesCard } from './NotificationPreferencesCard';

const prefs = {
  areas: [
    {
      key: 'containers',
      items: [
        { key: 'containers.started', action: 'started', policyEnabled: true, changeable: true, enabled: true },
        { key: 'containers.stopped', action: 'stopped', policyEnabled: true, changeable: false, enabled: true },
        { key: 'containers.deleted', action: 'deleted', policyEnabled: false, changeable: false, enabled: false },
      ],
    },
  ],
};

describe('Profile notification preferences', () => {
  let bodies: unknown[];

  beforeEach(() => {
    bodies = [];
    server.use(
      http.get('*/api/profile/notification-preferences', () => HttpResponse.json({ success: true, data: prefs })),
      http.put('*/api/profile/notification-preferences', async ({ request }) => {
        bodies.push(await request.json());
        return HttpResponse.json({ success: true, data: prefs });
      }),
    );
  });

  async function open() {
    const user = userEvent.setup();
    renderWithProviders(<NotificationPreferencesCard />);
    await user.click(await screen.findByRole('button', { name: /Containers/ }));
    return user;
  }

  it('shows an admin-locked item as on, disabled, with the administrator note', async () => {
    await open();
    expect(await screen.findByRole('switch', { name: 'Containers · Stopped: on' })).toBeDisabled();
    expect(screen.getByText('Set by your administrator')).toBeInTheDocument();
  });

  it('lists an item turned off for everyone as off and disabled', async () => {
    await open();
    const sw = await screen.findByRole('switch', { name: 'Containers · Deleted: on' });
    expect(sw).toBeDisabled();
    expect(sw).not.toBeChecked();
    expect(screen.getByText('Turned off for everyone by an administrator')).toBeInTheDocument();
  });

  it('sends only the chosen item when a changeable switch is toggled', async () => {
    const user = await open();
    await user.click(await screen.findByRole('switch', { name: 'Containers · Started: on' }));
    await waitFor(() => expect(bodies).toEqual([{ items: [{ item: 'containers.started', enabled: false }] }]));
  });
});
