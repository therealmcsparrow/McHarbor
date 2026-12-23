// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

import { screen, waitFor, within } from '@testing-library/react';
import userEvent from '@testing-library/user-event';
import { http, HttpResponse } from 'msw';
import { describe, expect, it, vi } from 'vitest';
import { describeDestructiveDialog } from '../../../../test/destructive';
import { grantPermissions } from '../../../../test/permissions';
import { server } from '../../../../test/server';
import type { MasterChange } from '../hooks/useEncryption';
import { renderWithHostToasts, ringStatus } from './encryptionFixtures';
import { MasterKeyCard } from './MasterKeyCard';
import { CancelMasterKeyDialog, ChangeMasterKeyDialog } from './MasterKeyDialogs';

const alone: MasterChange = {
  supported: true,
  live: false,
  pending: false,
  nodes: [{ id: 'a', name: 'server-a', alive: true, done: false }],
};

const sudo = (seen?: (body: unknown) => void) =>
  http.post('*/api/auth/sudo', async ({ request }) => {
    seen?.(await request.json());
    return HttpResponse.json({ success: true, data: { expiresAt: '2026-12-23T19:00:00Z', expiresIn: 300 } });
  });

const typePassword = async (user: ReturnType<typeof userEvent.setup>, dialog: HTMLElement) => {
  await user.type(within(dialog).getByLabelText(/password/i, { selector: 'input' }), 'correct horse');
};

describeDestructiveDialog({
  name: 'ChangeMasterKeyDialog',
  method: 'post',
  path: '*/api/encryption/master-key',
  permission: 'encryption.rotate',
  confirmLabel: 'Change master key',
  handlers: [sudo()],
  body: { acceptOffline: false },
  reportsSuccess: false,
  fill: typePassword,
  render: ({ onOpenChange }) => (
    <ChangeMasterKeyDialog open onOpenChange={onOpenChange} change={alone} onKey={() => undefined} />
  ),
});

describeDestructiveDialog({
  name: 'CancelMasterKeyDialog',
  method: 'delete',
  path: '*/api/encryption/master-key',
  permission: 'encryption.rotate',
  confirmLabel: 'Keep the old key',
  handlers: [sudo()],
  reportsSuccess: false,
  fill: typePassword,
  render: ({ onOpenChange }) => <CancelMasterKeyDialog open onOpenChange={onOpenChange} />,
});

describe('MasterKeyCard', () => {
  it('is absent while the vault seal replaces the master key itself', () => {
    grantPermissions(['encryption.rotate']);
    renderWithHostToasts(<MasterKeyCard enc={{ ...ringStatus, masterChange: { ...alone, supported: false } }} />);
    expect(screen.queryByText('Change master key')).not.toBeInTheDocument();
  });

  it('confirms the identity first and shows the new key once', async () => {
    grantPermissions(['encryption.rotate']);
    const order = vi.fn();
    server.use(
      sudo((body) => order('sudo', body)),
      http.post('*/api/encryption/master-key', async ({ request }) => {
        order('change', await request.json());
        return HttpResponse.json({ success: true, data: { live: false, masterKey: 'bmV3LWtleQ==' } });
      }),
    );
    const user = userEvent.setup();
    renderWithHostToasts(<MasterKeyCard enc={{ ...ringStatus, masterChange: alone }} />);
    await user.click(screen.getByRole('button', { name: 'Change master key' }));
    const dialog = await screen.findByRole('dialog');
    await typePassword(user, dialog);
    await user.click(within(dialog).getByRole('button', { name: 'Change master key' }));
    expect(await screen.findByText('bmV3LWtleQ==')).toBeInTheDocument();
    expect(order.mock.calls).toEqual([
      ['sudo', { scope: 'secrets.reveal', password: 'correct horse' }],
      ['change', { acceptOffline: false }],
    ]);
    await user.click(screen.getByRole('checkbox'));
    await user.click(screen.getByRole('button', { name: 'Done' }));
    await waitFor(() => expect(screen.queryByText('bmV3LWtleQ==')).not.toBeInTheDocument());
  });

  it('asks before leaving an offline server behind', async () => {
    grantPermissions(['encryption.rotate']);
    const change = { ...alone, nodes: [...alone.nodes, { id: 'b', name: 'server-b', alive: false, done: false }] };
    const user = userEvent.setup();
    renderWithHostToasts(
      <ChangeMasterKeyDialog open onOpenChange={() => undefined} change={change} onKey={() => undefined} />,
    );
    const dialog = await screen.findByRole('dialog');
    await typePassword(user, dialog);
    const confirm = within(dialog).getByRole('button', { name: 'Change master key' });
    expect(confirm).toBeDisabled();
    await user.click(within(dialog).getByRole('checkbox', { name: /server-b/ }));
    expect(confirm).toBeEnabled();
  });

  it('says which servers still run on the old key, and stops offering to cancel once one moved', () => {
    grantPermissions(['encryption.rotate']);
    const nodes = [
      { id: 'a', name: 'server-a', alive: true, done: true },
      { id: 'b', name: 'server-b', alive: true, done: false },
    ];
    renderWithHostToasts(<MasterKeyCard enc={{ ...ringStatus, masterChange: { ...alone, pending: true, nodes } }} />);
    expect(screen.getByText('New key')).toBeInTheDocument();
    expect(screen.getByText('Old key')).toBeInTheDocument();
    expect(screen.queryByRole('button', { name: 'Cancel the change' })).not.toBeInTheDocument();
  });

  it('explains why the key cannot be changed yet', () => {
    grantPermissions(['encryption.rotate']);
    renderWithHostToasts(<MasterKeyCard enc={{ ...ringStatus, runActive: true, masterChange: alone }} />);
    expect(screen.getByRole('button', { name: 'Change master key' })).toBeDisabled();
    expect(screen.getByText('A re-encryption run is in progress. Wait for it to finish.')).toBeInTheDocument();
  });
});
