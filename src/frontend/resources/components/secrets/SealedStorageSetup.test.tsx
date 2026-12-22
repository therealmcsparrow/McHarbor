// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

import { screen, waitFor, within } from '@testing-library/react';
import userEvent from '@testing-library/user-event';
import { http, HttpResponse } from 'msw';
import { describe, expect, it, vi } from 'vitest';
import { SealedStoragePanel } from './SealedStoragePanel';
import { grantPermissions } from '../../../test/permissions';
import { renderWithProviders } from '../../../test/render';
import { server } from '../../../test/server';

const ROOT = '/var/lib/mcharbor-sealed';

function serve(state: Record<string, unknown>, setupReply?: () => Response) {
  const setups = vi.fn();
  const verifies = vi.fn();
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
          agentSetup: true,
          defaultRoot: ROOT,
          ...state,
        },
      }),
    ),
    http.post('*/api/secrets/sealed-storage/env1/setup', async ({ request }) => {
      setups(await request.json());
      return setupReply ? setupReply() : HttpResponse.json({ success: true, data: { envId: 'env1', mode: 'plain' } });
    }),
    http.post('*/api/secrets/sealed-storage/env1/verify', async ({ request }) => {
      verifies(await request.json());
      return HttpResponse.json({ success: true, data: { envId: 'env1', mode: 'plain' } });
    }),
    http.post('*/api/auth/sudo', async ({ request }) => {
      sudo(await request.json());
      return HttpResponse.json({ success: true, data: { expiresAt: '2026-12-21T00:00:00Z', expiresIn: 300 } });
    }),
  );
  return { setups, verifies, sudo };
}

async function openConfirm(user: ReturnType<typeof userEvent.setup>) {
  await user.click(await screen.findByRole('button', { name: 'Set up TPM encryption' }));
  return screen.findByRole('dialog');
}

describe('SealedStorageSetup', () => {
  it('disables the setup and says why without a native agent, and when the host has no TPM2', async () => {
    grantPermissions(['secrets.sealed_storage.manage']);
    serve({ agentSetup: false });
    const first = renderWithProviders(<SealedStoragePanel envId="env1" />);
    expect(await screen.findByRole('button', { name: 'Set up TPM encryption' })).toBeDisabled();
    expect(screen.getByText(/needs a native McHarbor agent/)).toBeInTheDocument();
    first.unmount();

    serve({ agentSetup: false, tpmSupported: false, unsupportedReason: 'no_tpm2' });
    renderWithProviders(<SealedStoragePanel envId="env1" />);
    expect(await screen.findAllByText('This host has no TPM2 device.')).not.toHaveLength(0);
  });

  it('asks for confirmation naming the new encrypted disk, then steps up and posts the root and size once', async () => {
    grantPermissions(['secrets.sealed_storage.manage']);
    const { setups, sudo } = serve({});
    const user = userEvent.setup();
    renderWithProviders(<SealedStoragePanel envId="env1" />);

    const dialog = await openConfirm(user);
    expect(within(dialog).getByText(/formats a new encrypted disk file on the host/)).toBeInTheDocument();
    expect(within(dialog).getByLabelText('Folder on the host')).toHaveValue(ROOT);
    expect(setups).not.toHaveBeenCalled();

    await user.type(within(dialog).getByLabelText('Password'), 'hunter2');
    await user.click(within(dialog).getByRole('button', { name: 'Format and set up' }));

    await waitFor(() => expect(setups).toHaveBeenCalledWith({ root: ROOT, sizeBytes: 1073741824 }));
    expect(sudo).toHaveBeenCalledTimes(1);
    expect(setups).toHaveBeenCalledTimes(1);
  });

  it('keeps the dialog open and shows the server message when another setup is running', async () => {
    grantPermissions(['secrets.sealed_storage.manage']);
    serve({}, () =>
      HttpResponse.json(
        { success: false, error: 'A setup is already running on this environment', code: 'err.sealed.setup_busy' },
        { status: 409 },
      ),
    );
    const user = userEvent.setup();
    renderWithProviders(<SealedStoragePanel envId="env1" />);

    const dialog = await openConfirm(user);
    await user.type(within(dialog).getByLabelText('Password'), 'hunter2');
    await user.click(within(dialog).getByRole('button', { name: 'Format and set up' }));

    expect(await within(dialog).findByRole('alert')).toHaveTextContent('already running');
    expect(screen.getByRole('dialog')).toBeInTheDocument();
  });

  it('shows verified by agent, manual and failed, hides a verification of another root, and verify needs no step-up', async () => {
    grantPermissions(['secrets.sealed_storage.manage']);
    const { verifies, sudo } = serve({ verification: { state: 'verified', by: 'agent', root: ROOT } });
    const user = userEvent.setup();
    const view = renderWithProviders(<SealedStoragePanel envId="env1" />);
    expect(await screen.findByText('Verified by the agent')).toBeInTheDocument();

    await user.click(screen.getByRole('button', { name: 'Verify' }));
    await waitFor(() => expect(verifies).toHaveBeenCalledTimes(1));
    expect(sudo).not.toHaveBeenCalled();
    view.unmount();

    serve({ verification: { state: 'manual', by: 'marker', root: ROOT } });
    const manual = renderWithProviders(<SealedStoragePanel envId="env1" />);
    expect(await screen.findByText('Set up manually, not verified')).toBeInTheDocument();
    manual.unmount();

    serve({
      verification: { state: 'failed', by: 'agent', root: ROOT, checks: { tpm2Present: true, tpmKeyslot: false } },
    });
    const failed = renderWithProviders(<SealedStoragePanel envId="env1" />);
    await user.click(await screen.findByRole('button', { name: 'View the error' }));
    expect(await screen.findByText('TPM key slot enrolled')).toBeInTheDocument();
    failed.unmount();

    serve({ verification: { state: 'verified', by: 'agent', root: '/var/lib/mcharbor-sealed/old' } });
    renderWithProviders(<SealedStoragePanel envId="env1" />);
    await screen.findByRole('button', { name: 'Verify' });
    expect(screen.queryByText('Verified by the agent')).not.toBeInTheDocument();
  });

  it('disables setup and verify without secrets.sealed_storage.manage', async () => {
    grantPermissions(['secrets.view']);
    const { setups } = serve({});
    renderWithProviders(<SealedStoragePanel envId="env1" />);
    expect(await screen.findByText('Requires the secrets.sealed_storage.manage permission')).toBeInTheDocument();
    expect(screen.queryByRole('button', { name: 'Set up TPM encryption' })).not.toBeInTheDocument();
    expect(setups).not.toHaveBeenCalled();
  });
});
