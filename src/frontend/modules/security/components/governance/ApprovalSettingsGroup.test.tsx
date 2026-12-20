// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

import { screen, waitFor } from '@testing-library/react';
import userEvent from '@testing-library/user-event';
import { http, HttpResponse } from 'msw';
import { describe, expect, it } from 'vitest';
import { ApprovalSettingsGroup } from './ApprovalSettingsGroup';
import { grantPermissions } from '../../../../test/permissions';
import { renderWithProviders } from '../../../../test/render';
import { server } from '../../../../test/server';

const stored = { stepUpParkExpiryMinutes: 60, defaultMinutes: 60, minMinutes: 15, maxMinutes: 4320 };

function serve(puts: unknown[]) {
  server.use(
    http.get('*/api/approvals/settings', () => HttpResponse.json({ success: true, data: stored })),
    http.put('*/api/approvals/settings', async ({ request }) => {
      const body = (await request.json()) as { stepUpParkExpiryMinutes: number };
      puts.push(body);
      return HttpResponse.json({ success: true, data: { ...stored, ...body } });
    }),
  );
}

describe('ApprovalSettingsGroup', () => {
  it('shows the stored expiry with its bounds', async () => {
    grantPermissions(['approvals.view']);
    serve([]);
    renderWithProviders(<ApprovalSettingsGroup />);
    expect(await screen.findByLabelText('Parked request expiry (minutes)')).toHaveValue(60);
    expect(screen.getByText(/15 to 4320 minutes, default 60/)).toBeInTheDocument();
  });

  it('saves a changed value once', async () => {
    grantPermissions(['approvals.view', 'approvals.manage']);
    const puts: unknown[] = [];
    serve(puts);
    const user = userEvent.setup();
    renderWithProviders(<ApprovalSettingsGroup />);
    const input = await screen.findByLabelText('Parked request expiry (minutes)');
    const save = screen.getByRole('button', { name: 'Save' });
    expect(save).toBeDisabled();
    await user.clear(input);
    await user.type(input, '240');
    await user.click(save);
    await waitFor(() => expect(puts).toEqual([{ stepUpParkExpiryMinutes: 240 }]));
  });

  it('will not send a value outside the bounds', async () => {
    grantPermissions(['approvals.view', 'approvals.manage']);
    const puts: { stepUpParkExpiryMinutes: number }[] = [];
    serve(puts);
    const user = userEvent.setup();
    renderWithProviders(<ApprovalSettingsGroup />);
    const input = await screen.findByLabelText('Parked request expiry (minutes)');
    for (const bad of ['10', '4321']) {
      await user.clear(input);
      await user.type(input, bad);
      await user.tab();
      const save = screen.getByRole('button', { name: 'Save' });
      if (!(save as HTMLButtonElement).disabled) await user.click(save);
    }
    // NumberInput clamps a typed value into range, so whatever is sent stays within the bounds.
    expect(puts.every((p) => p.stepUpParkExpiryMinutes >= 15 && p.stepUpParkExpiryMinutes <= 4320)).toBe(true);
  });

  it('keeps Save disabled without approvals.manage', async () => {
    grantPermissions(['approvals.view']);
    serve([]);
    const user = userEvent.setup();
    renderWithProviders(<ApprovalSettingsGroup />);
    const input = await screen.findByLabelText('Parked request expiry (minutes)');
    await user.clear(input);
    await user.type(input, '90');
    expect(screen.getByRole('button', { name: 'Save' })).toBeDisabled();
  });
});
