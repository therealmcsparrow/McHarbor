// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

import { screen, waitFor, within } from '@testing-library/react';
import userEvent from '@testing-library/user-event';
import { http, HttpResponse } from 'msw';
import { beforeEach, describe, expect, it, vi } from 'vitest';
import { describeDestructiveDialog } from '../../../test/destructive';
import { grantPermissions } from '../../../test/permissions';
import { renderWithProviders } from '../../../test/render';
import { server } from '../../../test/server';
import { EnableSealDialog } from './EnableSealDialog';
import { CreateAutoUnsealDialog, RekeyDialog, ReshareDialog, RevokeAutoUnsealDialog } from './SealKeyDialogs';

const CURRENT = 'the current seal passphrase';
const NEXT = 'a brand new long passphrase';

describeDestructiveDialog({
  name: 'RekeyDialog',
  method: 'post',
  path: '*/api/seal/rekey',
  permission: 'seal.manage',
  confirmLabel: 'Replace the key',
  body: { passphrase: CURRENT, new: { passphrase: NEXT }, confirm: 'REKEY' },
  fill: async (user, dialog) => {
    await user.type(within(dialog).getByLabelText('Current seal passphrase'), CURRENT);
    await user.type(within(dialog).getByLabelText('New passphrase'), NEXT);
    await user.type(within(dialog).getByLabelText('Repeat the new passphrase'), NEXT);
    await user.type(within(dialog).getByLabelText('Type REKEY to confirm'), 'REKEY');
  },
  render: ({ onOpenChange, onSuccess }) => <RekeyDialog open onOpenChange={onOpenChange} onSuccess={onSuccess} />,
});

describeDestructiveDialog({
  name: 'RevokeAutoUnsealDialog',
  method: 'delete',
  path: '*/api/seal/auto-unseal/key1',
  permission: 'seal.manage',
  confirmLabel: 'Revoke key',
  render: ({ onOpenChange, onSuccess }) => (
    <RevokeAutoUnsealDialog
      target={{ id: 'key1', label: 'node 1' }}
      onOpenChange={onOpenChange}
      onSuccess={onSuccess}
    />
  ),
});

describe('seal changes in share mode', () => {
  const calls = vi.fn();
  let shares: Record<string, unknown> | undefined;

  beforeEach(() => {
    calls.mockReset();
    shares = undefined;
    grantPermissions(['seal.manage']);
    server.use(
      http.get('*/api/seal/status', () =>
        HttpResponse.json({
          success: true,
          data: { state: 'unsealed', sealed: false, enabled: true, nodeId: 'n1', shares },
        }),
      ),
      http.post('*/api/seal/sessions', () => {
        shares = { purpose: 'approve', have: 2, need: 2, expiresAt: '2026-12-22T18:00:00Z', complete: true };
        return HttpResponse.json({ success: true, data: { ...shares, id: 'session-1', have: 0, complete: false } });
      }),
      http.post('*/api/seal/reshare', async ({ request }) => {
        calls(await request.json());
        return HttpResponse.json({ success: true, data: { shares: ['MHS1-a', 'MHS1-b'], rotationStarted: false } });
      }),
    );
  });

  it('asks the holders first, then sends the completed request instead of a passphrase', async () => {
    const user = userEvent.setup();
    const onSuccess = vi.fn();
    renderWithProviders(
      <ReshareDialog open onOpenChange={vi.fn()} onSuccess={onSuccess} access={{ mode: 'shamir', need: 2 }} />,
    );
    const dialog = await screen.findByRole('dialog');
    const confirm = within(dialog).getByRole('button', { name: 'Reissue' });
    await user.type(within(dialog).getByLabelText('New passphrase'), NEXT);
    await user.type(within(dialog).getByLabelText('Repeat the new passphrase'), NEXT);
    expect(confirm).toBeDisabled();
    await user.click(within(dialog).getByRole('button', { name: 'Ask the share holders' }));
    expect(await within(dialog).findByText('Enough shares were entered. You can continue.')).toBeInTheDocument();
    await user.click(confirm);
    await waitFor(() => expect(onSuccess).toHaveBeenCalledTimes(1));
    expect(calls).toHaveBeenCalledWith({ sessionId: 'session-1', new: { passphrase: NEXT } });
  });
});

describe('CreateAutoUnsealDialog', () => {
  it('needs a name and the passphrase, and hands the file content over once', async () => {
    const calls = vi.fn();
    grantPermissions(['seal.manage']);
    server.use(
      http.post('*/api/seal/auto-unseal', async ({ request }) => {
        calls(await request.json());
        return HttpResponse.json({
          success: true,
          data: { id: 'k', label: 'node 1', fileContent: 'mcharbor-unseal:v1:x' },
        });
      }),
    );
    const user = userEvent.setup();
    const onSuccess = vi.fn();
    renderWithProviders(<CreateAutoUnsealDialog open onOpenChange={vi.fn()} onSuccess={onSuccess} />);
    const dialog = await screen.findByRole('dialog');
    const confirm = within(dialog).getByRole('button', { name: 'Add key' });
    await user.type(within(dialog).getByLabelText('Current seal passphrase'), CURRENT);
    expect(confirm).toBeDisabled();
    await user.type(within(dialog).getByLabelText('Name'), 'node 1');
    await user.click(confirm);
    await waitFor(() => expect(onSuccess).toHaveBeenCalledTimes(1));
    expect(calls).toHaveBeenCalledWith({ passphrase: CURRENT, label: 'node 1' });
    expect(onSuccess).toHaveBeenCalledWith(expect.objectContaining({ fileContent: 'mcharbor-unseal:v1:x' }));
  });
});

describe('EnableSealDialog with shares', () => {
  beforeEach(() => {
    vi.stubGlobal(
      'ResizeObserver',
      class {
        observe() {}
        unobserve() {}
        disconnect() {}
      },
    );
  });

  it('sends the number of shares and no passphrase', async () => {
    const calls = vi.fn();
    grantPermissions(['seal.manage']);
    server.use(
      http.post('*/api/seal/enable', async ({ request }) => {
        calls(await request.json());
        return HttpResponse.json({ success: true, data: { shares: ['MHS1-a'], keyFileRemoved: true } });
      }),
    );
    const user = userEvent.setup();
    renderWithProviders(<EnableSealDialog open onOpenChange={vi.fn()} />);
    const dialog = await screen.findByRole('dialog');
    await user.click(within(dialog).getByRole('button', { name: 'Open the seal with' }));
    await user.click(await screen.findByRole('button', { name: 'Key shares, one per person' }));
    expect(within(dialog).queryByLabelText('New passphrase')).toBeNull();
    await user.click(within(dialog).getByRole('button', { name: 'Turn on the seal' }));
    await waitFor(() => expect(calls).toHaveBeenCalledWith({ mode: 'shamir', shareThreshold: 2, shareCount: 3 }));
  });
});
