// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

import { screen, waitFor } from '@testing-library/react';
import userEvent from '@testing-library/user-event';
import { http, HttpResponse } from 'msw';
import { afterEach, describe, expect, it, vi } from 'vitest';
import { requestOptions, stubPasskeys } from '../../test/passkeys';
import { renderWithProviders } from '../../test/render';
import { server } from '../../test/server';
import { PasskeyButton } from './PasskeyButton';
import { useAuth } from './useAuth';

const finish = vi.fn();

function serve(status = 200, body: object = { user: { id: 'u1', username: 'admin' } }) {
  finish.mockReset();
  server.use(
    http.post('*/api/auth/passkey/begin', () => HttpResponse.json({ success: true, data: requestOptions })),
    http.post('*/api/auth/passkey/finish', async ({ request }) => {
      finish(await request.json());
      return HttpResponse.json(body, { status });
    }),
  );
}

describe('PasskeyButton', () => {
  afterEach(() => {
    vi.unstubAllGlobals();
    useAuth.setState({ user: null, isAuthenticated: false });
  });

  it('signs in with what the authenticator returned and asks for no password', async () => {
    const { get } = stubPasskeys();
    serve();
    const onResult = vi.fn();
    renderWithProviders(<PasskeyButton disabled={false} onResult={onResult} />);
    await userEvent.setup().click(await screen.findByRole('button', { name: 'Sign in with a passkey' }));
    await waitFor(() => expect(onResult).toHaveBeenCalledWith({ success: true }));
    const challenge = get.mock.calls[0]?.[0].publicKey?.challenge as Uint8Array;
    expect(new TextDecoder().decode(challenge)).toBe('a?>b');
    expect(finish.mock.calls[0]?.[0]).toMatchObject({
      credential: { rawId: 'Y3JlZA', response: { signature: 'c2ln', userHandle: 'dXNlcg' } },
    });
    expect(useAuth.getState().isAuthenticated).toBe(true);
  });

  it('says a refused passkey did not work, and stays signed out', async () => {
    stubPasskeys();
    serve(401, { success: false, error: 'Invalid username or password' });
    const onResult = vi.fn();
    renderWithProviders(<PasskeyButton disabled={false} onResult={onResult} />);
    await userEvent.setup().click(await screen.findByRole('button', { name: 'Sign in with a passkey' }));
    await waitFor(() => expect(onResult).toHaveBeenCalledTimes(1));
    expect(onResult.mock.calls[0]?.[0]).toMatchObject({
      success: false,
      error: 'That passkey did not work. Try again, or use your password.',
    });
    expect(useAuth.getState().isAuthenticated).toBe(false);
  });

  it('reports nothing when the user closes the prompt', async () => {
    const { get } = stubPasskeys();
    get.mockRejectedValueOnce(new DOMException('closed', 'NotAllowedError'));
    serve();
    const onResult = vi.fn();
    renderWithProviders(<PasskeyButton disabled={false} onResult={onResult} />);
    const button = await screen.findByRole('button', { name: 'Sign in with a passkey' });
    await userEvent.setup().click(button);
    await waitFor(() => expect(button).toBeEnabled());
    expect(onResult).not.toHaveBeenCalled();
    expect(finish).not.toHaveBeenCalled();
  });

  it('is not offered on another address than the one passkeys belong to', async () => {
    stubPasskeys('https://elsewhere.example.com');
    renderWithProviders(<PasskeyButton disabled={false} onResult={vi.fn()} />);
    await new Promise((resolve) => setTimeout(resolve, 50));
    expect(screen.queryByRole('button')).toBeNull();
  });
});
