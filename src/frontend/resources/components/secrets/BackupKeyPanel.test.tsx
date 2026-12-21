// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

import { screen, waitFor } from '@testing-library/react';
import userEvent from '@testing-library/user-event';
import { http, HttpResponse } from 'msw';
import { describe, expect, it, vi } from 'vitest';
import { BackupKeyPanel } from './BackupKeyPanel';
import { grantPermissions } from '../../../test/permissions';
import { renderWithProviders } from '../../../test/render';
import { server } from '../../../test/server';

function serve(configured: boolean) {
  const puts = vi.fn();
  const sudo = vi.fn();
  server.use(
    http.get('*/api/secrets/backup-key', () =>
      HttpResponse.json({
        success: true,
        data: configured
          ? { configured: true, keyId: 'bk-1', setBy: 'admin', setAt: '2026-12-01T10:00:00Z', previousKeys: 2 }
          : { configured: false, previousKeys: 0 },
      }),
    ),
    http.put('*/api/secrets/backup-key', async ({ request }) => {
      puts(await request.json());
      return HttpResponse.json({ success: true, data: { configured: true, keyId: 'bk-2', previousKeys: 3 } });
    }),
    http.post('*/api/auth/sudo', async ({ request }) => {
      sudo(await request.json());
      return HttpResponse.json({ success: true, data: { expiresAt: '2026-12-21T00:00:00Z', expiresIn: 300 } });
    }),
  );
  return { puts, sudo };
}

describe('BackupKeyPanel', () => {
  it('shows the active key metadata and never a passphrase', async () => {
    grantPermissions(['secrets.backup_key.manage']);
    serve(true);
    renderWithProviders(<BackupKeyPanel />);

    expect(await screen.findByText('bk-1')).toBeInTheDocument();
    expect(screen.getByText('admin')).toBeInTheDocument();
    expect(screen.getByText('2')).toBeInTheDocument();
  });

  it('keeps Save disabled until the passphrases match and are long enough, then steps up and saves once', async () => {
    grantPermissions(['secrets.backup_key.manage']);
    const { puts, sudo } = serve(false);
    const user = userEvent.setup();
    renderWithProviders(<BackupKeyPanel />);

    await user.click(await screen.findByRole('button', { name: 'Set new passphrase' }));
    const save = screen.getByRole('button', { name: 'Set passphrase' });
    await user.type(screen.getByLabelText('New passphrase'), 'a long enough phrase');
    await user.type(screen.getByLabelText('Repeat passphrase'), 'a different phrase!');
    await user.type(screen.getByLabelText('Password'), 'hunter2');
    expect(save).toBeDisabled();
    expect(screen.getByText('The passphrases do not match.')).toBeInTheDocument();

    await user.clear(screen.getByLabelText('Repeat passphrase'));
    await user.type(screen.getByLabelText('Repeat passphrase'), 'a long enough phrase');
    await user.click(save);

    await waitFor(() => expect(puts).toHaveBeenCalledWith({ passphrase: 'a long enough phrase' }));
    expect(sudo).toHaveBeenCalledTimes(1);
    expect(puts).toHaveBeenCalledTimes(1);
  });

  it('disables Set new passphrase without secrets.backup_key.manage', async () => {
    grantPermissions(['secrets.view']);
    serve(false);
    renderWithProviders(<BackupKeyPanel />);

    expect(await screen.findByText('Requires the secrets.backup_key.manage permission')).toBeInTheDocument();
    expect(screen.getByRole('button', { name: 'Set new passphrase' })).toBeDisabled();
  });
});
