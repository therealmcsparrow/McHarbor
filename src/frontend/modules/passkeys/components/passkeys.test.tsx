// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

import { screen, waitFor, within } from '@testing-library/react';
import userEvent from '@testing-library/user-event';
import { http, HttpResponse } from 'msw';
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest';
import { creationOptions, stubPasskeys } from '../../../test/passkeys';
import { grantPermissions } from '../../../test/permissions';
import { renderWithProviders } from '../../../test/render';
import { server } from '../../../test/server';
import { MyPasskeysSection } from './MyPasskeysSection';
import { PasskeyAddressCard } from './PasskeyAddressCard';
import { UserPasskeysCard } from './UserPasskeysCard';

const item = {
  id: 'p1',
  name: 'laptop',
  usable: true,
  synced: false,
  lastUsedAt: null,
  createdAt: '2026-12-22T10:00:00Z',
};
const calls = vi.fn();

function record(name: string, data: unknown = null) {
  return async ({ request }: { request: Request }) => {
    const text = await request.text();
    calls(name, text ? JSON.parse(text) : undefined);
    return HttpResponse.json({ success: true, data });
  };
}

describe('passkeys', () => {
  beforeEach(() => {
    calls.mockReset();
    server.use(
      http.get('*/api/passkeys', () => HttpResponse.json({ success: true, data: [item] })),
      http.get('*/api/users/u2/passkeys', () => HttpResponse.json({ success: true, data: [item] })),
      http.get('*/api/passkeys/settings', () =>
        HttpResponse.json({
          success: true,
          data: { origin: 'https://harbor.example.com', host: 'harbor.example.com', forHost: 2, other: 0 },
        }),
      ),
      http.post('*/api/auth/sudo', record('sudo', { expiresAt: '', expiresIn: 300 })),
      http.post('*/api/passkeys/register/begin', record('begin', creationOptions)),
      http.post('*/api/passkeys/register/finish', record('finish', item)),
      http.delete('*/api/passkeys/p1', record('remove')),
      http.delete('*/api/users/u2/passkeys/p1', record('remove user')),
      http.put('*/api/passkeys/settings', record('save', {})),
    );
  });
  afterEach(() => vi.unstubAllGlobals());

  it('adds a passkey: who you are first, then the device, then the server', async () => {
    const { create } = stubPasskeys();
    const user = userEvent.setup();
    renderWithProviders(<MyPasskeysSection />);
    const add = screen.getByRole('button', { name: 'Add passkey' });
    await waitFor(() => expect(add).toBeEnabled());
    await user.click(add);
    const dialog = await screen.findByRole('dialog');
    const go = within(dialog).getByRole('button', { name: 'Continue' });
    await user.type(within(dialog).getByLabelText('Password'), 'hunter2');
    expect(go).toBeDisabled();
    await user.type(within(dialog).getByLabelText('Name'), 'work laptop');
    await user.click(go);
    await waitFor(() => expect(screen.queryByRole('dialog')).toBeNull());
    expect(calls.mock.calls.map(([name]) => name as string)).toEqual(['sudo', 'begin', 'finish']);
    expect(calls).toHaveBeenCalledWith('sudo', { scope: 'passkeys.manage', password: 'hunter2' });
    expect(calls).toHaveBeenCalledWith('finish', expect.objectContaining({ name: 'work laptop' }));
    expect(create).toHaveBeenCalledTimes(1);
  });

  it('keeps the dialog and stores nothing when the prompt is closed', async () => {
    const { create } = stubPasskeys();
    create.mockRejectedValueOnce(new DOMException('closed', 'NotAllowedError'));
    const user = userEvent.setup();
    renderWithProviders(<MyPasskeysSection />);
    const add = screen.getByRole('button', { name: 'Add passkey' });
    await waitFor(() => expect(add).toBeEnabled());
    await user.click(add);
    const dialog = await screen.findByRole('dialog');
    await user.type(within(dialog).getByLabelText('Name'), 'phone');
    await user.type(within(dialog).getByLabelText('Password'), 'hunter2');
    await user.click(within(dialog).getByRole('button', { name: 'Continue' }));
    expect(await within(dialog).findByText('No passkey was made. Try again when you are ready.')).toBeInTheDocument();
    expect(calls).not.toHaveBeenCalledWith('finish', expect.anything());
  });

  it('says why adding is off where passkeys do not work, and still lists them', async () => {
    renderWithProviders(<MyPasskeysSection />);
    expect(await screen.findByText('laptop')).toBeInTheDocument();
    expect(screen.getByRole('button', { name: 'Add passkey' })).toBeDisabled();
    expect(screen.getByText(/Passkeys do not work on this address/)).toBeInTheDocument();
  });

  it('removes a passkey only after confirming who you are', async () => {
    const user = userEvent.setup();
    renderWithProviders(<MyPasskeysSection />);
    await user.click(await screen.findByRole('button', { name: 'Remove laptop' }));
    const dialog = await screen.findByRole('dialog');
    const submit = within(dialog).getByRole('button', { name: 'Remove passkey' });
    expect(submit).toBeDisabled();
    await user.type(within(dialog).getByLabelText('Password'), 'hunter2');
    await user.click(submit);
    await waitFor(() => expect(calls.mock.calls.map(([name]) => name as string)).toEqual(['sudo', 'remove']));
  });

  it('lets an administrator remove a passkey, and only one with users.manage', async () => {
    grantPermissions(['users.view', 'users.manage']);
    const user = userEvent.setup();
    const view = renderWithProviders(<UserPasskeysCard userId="u2" />);
    await user.click(await screen.findByRole('button', { name: 'Remove laptop' }));
    await user.click(within(await screen.findByRole('dialog')).getByRole('button', { name: 'Remove passkey' }));
    await waitFor(() => expect(calls).toHaveBeenCalledWith('remove user', undefined));
    view.unmount();
    grantPermissions(['users.view']);
    renderWithProviders(<UserPasskeysCard userId="u2" />);
    expect(await screen.findByRole('button', { name: 'Remove laptop' })).toBeDisabled();
  });

  it('warns that another host name strands passkeys, but not another port', async () => {
    grantPermissions(['settings.view', 'settings.manage']);
    const user = userEvent.setup();
    renderWithProviders(<PasskeyAddressCard />);
    const field = await screen.findByLabelText('Web address of McHarbor');
    await user.clear(field);
    await user.type(field, 'https://harbor.example.com:8705');
    expect(screen.queryByText(/passkeys stop working/)).toBeNull();
    await user.clear(field);
    await user.type(field, 'https://other.example.com');
    expect(screen.getByText(/2 passkeys stop working/)).toBeInTheDocument();
    await user.click(screen.getByRole('button', { name: 'Save' }));
    await waitFor(() => expect(calls).toHaveBeenCalledWith('save', { origin: 'https://other.example.com' }));
  });

  it('does not let a viewer change the address', async () => {
    grantPermissions(['settings.view']);
    renderWithProviders(<PasskeyAddressCard />);
    await userEvent.setup().type(await screen.findByLabelText('Web address of McHarbor'), '1');
    expect(screen.getByRole('button', { name: 'Save' })).toBeDisabled();
  });
});
