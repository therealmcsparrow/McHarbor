// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

import { screen, waitFor, within } from '@testing-library/react';
import userEvent from '@testing-library/user-event';
import { http, HttpResponse } from 'msw';
import { describe, expect, it, vi } from 'vitest';
import { SealedShellControls } from './SealedShellControls';
import { grantPermissions } from '../../../../test/permissions';
import { renderWithProviders } from '../../../../test/render';
import { server } from '../../../../test/server';

describe('SealedShellControls', () => {
  it('always says the shell is unprivileged, and hides the root option without secrets.mount.view', () => {
    grantPermissions(['containers.view']);
    renderWithProviders(<SealedShellControls onRootShell={() => {}} />);

    expect(screen.getByText(/Shell runs as an unprivileged user/)).toBeInTheDocument();
    expect(screen.queryByRole('button', { name: 'Open root shell' })).not.toBeInTheDocument();
  });

  it('opens the root shell only after a step-up succeeds', async () => {
    grantPermissions(['secrets.mount.view']);
    const sudo = vi.fn();
    server.use(
      http.post('*/api/auth/sudo', async ({ request }) => {
        sudo(await request.json());
        return HttpResponse.json({ success: true, data: { expiresAt: '2026-12-21T00:00:00Z', expiresIn: 300 } });
      }),
    );
    const onRootShell = vi.fn();
    const user = userEvent.setup();
    renderWithProviders(<SealedShellControls onRootShell={onRootShell} />);

    await user.click(screen.getByRole('button', { name: 'Open root shell' }));
    expect(onRootShell).not.toHaveBeenCalled();
    await user.type(await screen.findByLabelText('Password'), 'hunter2');
    await user.click(within(await screen.findByRole('dialog')).getByRole('button', { name: 'Open root shell' }));

    await waitFor(() => expect(onRootShell).toHaveBeenCalledTimes(1));
    expect(sudo).toHaveBeenCalledWith(expect.objectContaining({ scope: 'secrets.reveal', password: 'hunter2' }));
  });

  it('does not open the shell when the step-up is refused, and shows the refusal', async () => {
    grantPermissions(['secrets.mount.view']);
    server.use(
      http.post('*/api/auth/sudo', () =>
        HttpResponse.json({ success: false, error: 'Wrong password' }, { status: 401 }),
      ),
    );
    const onRootShell = vi.fn();
    const user = userEvent.setup();
    renderWithProviders(<SealedShellControls onRootShell={onRootShell} />);

    await user.click(screen.getByRole('button', { name: 'Open root shell' }));
    await user.type(await screen.findByLabelText('Password'), 'nope');
    await user.click(within(await screen.findByRole('dialog')).getByRole('button', { name: 'Open root shell' }));

    expect(await screen.findByRole('alert')).toHaveTextContent('Wrong password');
    expect(onRootShell).not.toHaveBeenCalled();
  });
});
