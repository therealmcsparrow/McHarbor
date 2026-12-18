// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

import { screen, waitFor } from '@testing-library/react';
import userEvent from '@testing-library/user-event';
import { http, HttpResponse } from 'msw';
import { describe, expect, it, vi } from 'vitest';
import { SecretSettingsTab } from './SecretSettingsTab';
import { grantPermissions } from '../../../../test/permissions';
import { renderWithProviders } from '../../../../test/render';
import { server } from '../../../../test/server';

function serve(soloReveal: boolean) {
  const puts = vi.fn();
  const sudo = vi.fn();
  server.use(
    http.get('*/api/secrets/settings', () => HttpResponse.json({ success: true, data: { soloReveal } })),
    http.put('*/api/secrets/settings', async ({ request }) => {
      const body = (await request.json()) as { soloReveal: boolean };
      puts(body);
      return HttpResponse.json({ success: true, data: body });
    }),
    http.post('*/api/auth/sudo', async ({ request }) => {
      sudo(await request.json());
      return HttpResponse.json({ success: true, data: { expiresAt: '2026-12-19T00:00:00Z', expiresIn: 300 } });
    }),
  );
  return { puts, sudo };
}

describe('SecretSettingsTab', () => {
  it('without secrets.manage_global the switch is disabled and the key is named', async () => {
    grantPermissions(['secrets.view']);
    serve(false);
    renderWithProviders(<SecretSettingsTab />);

    const toggle = await screen.findByRole('switch', { name: 'Solo reveal' });
    expect(toggle).toBeDisabled();
    expect(screen.getByText('Requires the secrets.manage_global permission')).toBeInTheDocument();
  });

  it('turning it on asks for a step-up first, then saves once', async () => {
    grantPermissions(['secrets.view', 'secrets.manage_global']);
    const { puts, sudo } = serve(false);
    const user = userEvent.setup();
    renderWithProviders(<SecretSettingsTab />);

    await user.click(await screen.findByRole('switch', { name: 'Solo reveal' }));
    expect(puts).not.toHaveBeenCalled();
    expect(await screen.findByRole('dialog')).toHaveTextContent(
      'Administrators can read secret values without a second person approving.',
    );
    await user.type(screen.getByLabelText('Password'), 'hunter2');
    await user.click(screen.getByRole('button', { name: 'Turn on' }));

    await waitFor(() => expect(puts).toHaveBeenCalledWith({ soloReveal: true }));
    expect(sudo).toHaveBeenCalledTimes(1);
    expect(puts).toHaveBeenCalledTimes(1);
  });

  it('turning it off needs no step-up', async () => {
    grantPermissions(['secrets.view', 'secrets.manage_global']);
    const { puts, sudo } = serve(true);
    const user = userEvent.setup();
    renderWithProviders(<SecretSettingsTab />);

    await user.click(await screen.findByRole('switch', { name: 'Solo reveal' }));
    await waitFor(() => expect(puts).toHaveBeenCalledWith({ soloReveal: false }));
    expect(sudo).not.toHaveBeenCalled();
  });
});
