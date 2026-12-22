// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

import { screen, waitFor } from '@testing-library/react';
import userEvent from '@testing-library/user-event';
import { http, HttpResponse } from 'msw';
import { describe, expect, it, vi } from 'vitest';
import { SealedStoragePanel } from './SealedStoragePanel';
import { grantPermissions } from '../../../test/permissions';
import { renderWithProviders } from '../../../test/render';
import { server } from '../../../test/server';

function serve(state: Record<string, unknown>) {
  const puts = vi.fn();
  const sudo = vi.fn();
  server.use(
    http.get('*/api/secrets/sealed-storage/env1', () =>
      HttpResponse.json({
        success: true,
        data: {
          envId: 'env1',
          mode: 'plain',
          root: '',
          verifiedState: '',
          verifiedAt: '',
          tpmSupported: true,
          ...state,
        },
      }),
    ),
    http.put('*/api/secrets/sealed-storage/env1', async ({ request }) => {
      puts(await request.json());
      return HttpResponse.json({ success: true, data: { envId: 'env1', mode: 'tpm', tpmSupported: true } });
    }),
    http.post('*/api/auth/sudo', async ({ request }) => {
      sudo(await request.json());
      return HttpResponse.json({ success: true, data: { expiresAt: '2026-12-21T00:00:00Z', expiresIn: 300 } });
    }),
  );
  return { puts, sudo };
}

describe('SealedStoragePanel', () => {
  it('disables the TPM option and says why when the host cannot offer it', async () => {
    grantPermissions(['secrets.sealed_storage.manage']);
    serve({ tpmSupported: false, unsupportedReason: 'docker_desktop' });
    renderWithProviders(<SealedStoragePanel envId="env1" />);

    const tpm = await screen.findByRole('radio', { name: /TPM-protected folder/ });
    expect(tpm).toBeDisabled();
    expect(
      screen.getByText('Docker Desktop has no TPM-protected folder, so this option is not available here.'),
    ).toBeInTheDocument();
    expect(screen.getByRole('radio', { name: /Plain volumes/ })).toBeChecked();
  });

  it('switching to TPM steps up first, then saves once and says a redeploy is needed', async () => {
    grantPermissions(['secrets.sealed_storage.manage']);
    const { puts, sudo } = serve({});
    const user = userEvent.setup();
    renderWithProviders(<SealedStoragePanel envId="env1" />);

    await user.click(await screen.findByRole('radio', { name: /TPM-protected folder/ }));
    expect(puts).not.toHaveBeenCalled();
    await user.type(await screen.findByLabelText('Password'), 'hunter2');
    await user.click(screen.getByRole('button', { name: 'Change storage' }));

    await waitFor(() => expect(puts).toHaveBeenCalledWith({ mode: 'tpm' }));
    expect(sudo).toHaveBeenCalledTimes(1);
    expect(puts).toHaveBeenCalledTimes(1);
    expect(await screen.findByRole('status')).toHaveTextContent('Redeploy needed');
  });

  it('without secrets.sealed_storage.manage it names the key and makes no request', async () => {
    grantPermissions(['secrets.view']);
    const { puts } = serve({});
    renderWithProviders(<SealedStoragePanel envId="env1" />);

    expect(await screen.findByText('Requires the secrets.sealed_storage.manage permission')).toBeInTheDocument();
    expect(screen.queryByRole('radio')).not.toBeInTheDocument();
    expect(puts).not.toHaveBeenCalled();
  });
});
