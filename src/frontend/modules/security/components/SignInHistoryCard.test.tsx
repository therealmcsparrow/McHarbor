// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

import { screen, waitFor } from '@testing-library/react';
import userEvent from '@testing-library/user-event';
import { http, HttpResponse } from 'msw';
import { describe, expect, it } from 'vitest';
import { grantPermissions } from '../../../test/permissions';
import { renderWithProviders } from '../../../test/render';
import { server } from '../../../test/server';
import { SignInHistoryCard } from './SignInHistoryCard';

const KEY = 'security.signin_history_days';

function serveStored(value: string | null, writes: unknown[]) {
  server.use(
    http.get(`*/api/settings/${KEY}`, () =>
      value === null
        ? HttpResponse.json({ success: false, error: 'not found' }, { status: 404 })
        : HttpResponse.json({
            success: true,
            data: { id: 's1', key: KEY, value, category: 'security', updatedAt: '' },
          }),
    ),
    http.put(`*/api/settings/${KEY}`, async ({ request }) => {
      writes.push(await request.json());
      return HttpResponse.json({ success: true, data: null });
    }),
  );
}

describe('SignInHistoryCard', () => {
  it('shows the 90-day default when nothing is stored and saves a value inside the bounds', async () => {
    grantPermissions(['settings.manage']);
    const writes: unknown[] = [];
    serveStored(null, writes);
    renderWithProviders(<SignInHistoryCard />);

    const field = await screen.findByLabelText('Keep sign-in history (days)');
    expect(field).toHaveValue(90);
    expect(screen.getByText('Between 7 and 365 days.')).toBeInTheDocument();

    await userEvent.clear(field);
    await userEvent.type(field, '30');
    await userEvent.click(screen.getByRole('button', { name: 'Save' }));
    await waitFor(() => expect(writes).toEqual([{ key: KEY, value: '30', category: 'security' }]));
  });

  it('refuses a value outside 7 to 365 days without sending it', async () => {
    grantPermissions(['settings.manage']);
    const writes: unknown[] = [];
    serveStored('120', writes);
    renderWithProviders(<SignInHistoryCard />);

    const field = await screen.findByLabelText('Keep sign-in history (days)');
    await waitFor(() => expect(field).toHaveValue(120));
    for (const bad of ['6', '366']) {
      await userEvent.clear(field);
      await userEvent.type(field, bad);
      await userEvent.click(screen.getByRole('button', { name: 'Save' }));
      expect(await screen.findByText('Enter a number between 7 and 365 days.')).toBeInTheDocument();
    }
    expect(writes).toEqual([]);
  });

  it('disables saving for a user without settings.manage', async () => {
    grantPermissions(['settings.view']);
    serveStored('90', []);
    renderWithProviders(<SignInHistoryCard />);
    await screen.findByLabelText('Keep sign-in history (days)');
    expect(screen.getByRole('button', { name: 'Save' })).toBeDisabled();
  });
});
