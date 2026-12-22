// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

import { screen } from '@testing-library/react';
import userEvent from '@testing-library/user-event';
import { http, HttpResponse } from 'msw';
import { MemoryRouter } from 'react-router';
import { beforeEach, describe, expect, it, vi } from 'vitest';
import { useAuth } from '@core/auth/useAuth';
import { grantPermissions } from '../../../test/permissions';
import { renderWithProviders } from '../../../test/render';
import { server } from '../../../test/server';
import UnsealPage from './UnsealPage';

type Status = {
  state: string;
  sealed: boolean;
  enabled: boolean;
  nodeId: string;
  lockedUntil?: string;
  mode?: string;
  shares?: unknown;
};

const sealed: Status = { state: 'sealed', sealed: true, enabled: true, nodeId: 'n1' };

function serveStatus(status: () => Status) {
  server.use(http.get('*/api/seal/status', () => HttpResponse.json({ success: true, data: status() })));
}

function mount() {
  return renderWithProviders(
    <MemoryRouter>
      <UnsealPage />
    </MemoryRouter>,
  );
}

describe('UnsealPage', () => {
  const calls = vi.fn();

  beforeEach(() => {
    calls.mockReset();
  });

  it('sends the passphrase once and shows the sign-in link after the unseal', async () => {
    let current = sealed;
    serveStatus(() => current);
    server.use(
      http.post('*/api/seal/unseal', async ({ request }) => {
        calls(await request.json());
        current = { ...sealed, state: 'unsealed', sealed: false };
        return HttpResponse.json({ success: true, data: { state: 'unsealed' } });
      }),
    );
    const user = userEvent.setup();
    mount();
    await user.type(await screen.findByLabelText('Seal passphrase'), 'correct horse battery staple');
    await user.click(screen.getByRole('button', { name: 'Unseal' }));
    expect(await screen.findByRole('link', { name: 'Sign in' })).toBeInTheDocument();
    expect(calls).toHaveBeenCalledTimes(1);
    expect(calls).toHaveBeenCalledWith({ passphrase: 'correct horse battery staple' });
  });

  it('shows the server message intact and stays sealed on a wrong passphrase', async () => {
    serveStatus(() => sealed);
    const message = 'The passphrase or recovery key is not correct (attempt 3)';
    server.use(
      http.post('*/api/seal/unseal', () =>
        HttpResponse.json({ success: false, error: message, code: 'err.seal.bad_credential' }, { status: 400 }),
      ),
    );
    const user = userEvent.setup();
    mount();
    await user.type(await screen.findByLabelText('Seal passphrase'), 'wrong passphrase here');
    await user.click(screen.getByRole('button', { name: 'Unseal' }));
    expect(await screen.findByText(message)).toBeInTheDocument();
    expect(screen.getByLabelText('Seal passphrase')).toBeInTheDocument();
  });

  it('counts down a lockout and keeps the submit disabled until it ends', async () => {
    serveStatus(() => ({ ...sealed, lockedUntil: new Date(Date.now() + 90_000).toISOString() }));
    const user = userEvent.setup();
    mount();
    await user.type(await screen.findByLabelText('Seal passphrase'), 'correct horse battery staple');
    expect(await screen.findByText(/Try again in 1:(29|30)/)).toBeInTheDocument();
    expect(screen.getByRole('button', { name: 'Unseal' })).toBeDisabled();
  });

  it('switches to the recovery key and sends it as recoveryKey', async () => {
    serveStatus(() => sealed);
    server.use(
      http.post('*/api/seal/unseal', async ({ request }) => {
        calls(await request.json());
        return HttpResponse.json({ success: true, data: { state: 'unsealed' } });
      }),
    );
    const user = userEvent.setup();
    mount();
    await user.click(await screen.findByRole('button', { name: 'Use the recovery key instead' }));
    await user.type(screen.getByLabelText('Recovery key'), 'MHR1-ABCD');
    await user.click(screen.getByRole('button', { name: 'Unseal' }));
    await vi.waitFor(() => expect(calls).toHaveBeenCalledWith({ recoveryKey: 'MHR1-ABCD' }));
  });

  it('sends a signed-in seal.manage user through the authenticated route, past the lockout', async () => {
    serveStatus(() => ({ ...sealed, lockedUntil: new Date(Date.now() + 90_000).toISOString() }));
    server.use(
      http.post('*/api/seal/unseal/admin', async ({ request }) => {
        calls(await request.json());
        return HttpResponse.json({ success: true, data: { state: 'unsealed' } });
      }),
    );
    useAuth.setState({ isAuthenticated: true });
    grantPermissions(['seal.manage']);
    try {
      const user = userEvent.setup();
      mount();
      await user.type(await screen.findByLabelText('Seal passphrase'), 'correct horse battery staple');
      expect(screen.queryByText(/Try again in/)).not.toBeInTheDocument();
      await user.click(screen.getByRole('button', { name: 'Unseal' }));
      await vi.waitFor(() => expect(calls).toHaveBeenCalledWith({ passphrase: 'correct horse battery staple' }));
    } finally {
      useAuth.setState({ isAuthenticated: false });
    }
  });

  it('offers sign-in, not the form, on a node that is not sealed', async () => {
    serveStatus(() => ({ state: 'disabled', sealed: false, enabled: false, nodeId: 'n1' }));
    mount();
    expect(await screen.findByRole('link', { name: 'Sign in' })).toBeInTheDocument();
    expect(screen.queryByLabelText('Seal passphrase')).not.toBeInTheDocument();
  });

  it('takes one share at a time in share mode, clears it, and shows how many are in', async () => {
    let have = 0;
    const shares = () => ({ purpose: 'unseal', have, need: 2, expiresAt: '2026-12-22T18:00:00Z', complete: false });
    serveStatus(() => ({ ...sealed, mode: 'shamir', ...(have > 0 ? { shares: shares() } : {}) }));
    server.use(
      http.post('*/api/seal/unseal', async ({ request }) => {
        calls(await request.json());
        have += 1;
        return HttpResponse.json({ success: true, data: { state: 'sealed', shares: shares() } });
      }),
    );
    const user = userEvent.setup();
    mount();
    const field = await screen.findByLabelText('Your key share');
    expect(screen.queryByLabelText('Seal passphrase')).toBeNull();
    await user.type(field, ' MHS1-one ');
    await user.click(screen.getByRole('button', { name: 'Enter share' }));
    expect(await screen.findByText(/1 of 2 shares entered/)).toBeInTheDocument();
    expect(calls).toHaveBeenCalledWith({ share: 'MHS1-one' });
    expect(field).toHaveValue('');
    await user.click(screen.getByRole('button', { name: 'Use the recovery key instead' }));
    expect(screen.getByLabelText('Recovery key')).toBeInTheDocument();
  });

  it('asks a holder to approve a change on an unsealed node only while one is requested', async () => {
    serveStatus(() => ({
      ...sealed,
      state: 'unsealed',
      sealed: false,
      mode: 'shamir',
      shares: { purpose: 'approve', have: 0, need: 2, expiresAt: '2026-12-22T18:00:00Z', complete: false },
    }));
    mount();
    expect(await screen.findByLabelText('Your key share')).toBeInTheDocument();
    expect(screen.getByText(/asks the share holders to approve a change/)).toBeInTheDocument();
  });
});
