// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

import { fireEvent, screen, waitFor } from '@testing-library/react';
import userEvent from '@testing-library/user-event';
import { http, HttpResponse } from 'msw';
import { beforeEach, describe, expect, it, vi } from 'vitest';
import type { Secret } from '@core/types/secrets';
import { grantPermissions } from '../../../test/permissions';
import { renderWithProviders } from '../../../test/render';
import { server } from '../../../test/server';
import { NewSecretPane } from './NewSecretPane';
import { SecretInsertProvider } from './SecretInsertProvider';

const created: Secret = {
  id: 'new1',
  name: 'API_KEY',
  kind: 'password',
  scope: 'environment',
  version: 1,
  generated: false,
  system: false,
  createdAt: '2026-12-16T00:00:00Z',
  updatedAt: '2026-12-16T00:00:00Z',
  referenceCount: 0,
  autoApply: false,
  staleCount: 0,
};

describe('NewSecretPane', () => {
  beforeEach(() => {
    grantPermissions(['secrets.view', 'secrets.use', 'secrets.manage']);
  });

  it('global scope option needs secrets.manage_global', async () => {
    const user = userEvent.setup();
    renderWithProviders(
      <NewSecretPane
        defaultScope="environment"
        allowedScopes={['global', 'environment']}
        onCreated={vi.fn()}
        onCancel={vi.fn()}
      />,
    );

    const global = screen.getByRole('button', { name: 'Global' });
    expect(global).toBeDisabled();
    expect(screen.getByRole('button', { name: 'Environment' })).toBeEnabled();
    await user.hover(global.parentElement as HTMLElement);
    expect(await screen.findAllByText('Requires the secrets.manage_global permission')).not.toHaveLength(0);
  });

  it('defaults to the narrowest allowed scope', async () => {
    const posts = vi.fn();
    const user = userEvent.setup();
    server.use(
      http.post('*/api/secrets', async ({ request }) => {
        posts(await request.json());
        return HttpResponse.json({ success: true, data: { secret: created, value: 'v' } });
      }),
    );
    renderWithProviders(
      <NewSecretPane
        defaultScope="environment"
        allowedScopes={['global', 'environment']}
        onCreated={vi.fn()}
        onCancel={vi.fn()}
      />,
    );

    await user.type(screen.getByLabelText('Name'), 'API_KEY');
    await user.type(screen.getByLabelText('Value'), 'x');
    await user.click(screen.getByRole('button', { name: 'Create secret' }));

    await waitFor(() => expect(posts).toHaveBeenCalledTimes(1));
    expect(posts.mock.calls[0]?.[0]).toMatchObject({ scope: 'environment' });
  });

  it('server error keeps the pane open with the message', async () => {
    const message = 'A secret named API_KEY already exists at this scope';
    const user = userEvent.setup();
    const onCreated = vi.fn();
    server.use(
      http.post('*/api/secrets', () =>
        HttpResponse.json({ success: false, error: message, code: 'err.secrets.duplicate' }, { status: 409 }),
      ),
    );
    const { client } = renderWithProviders(
      <NewSecretPane
        defaultScope="environment"
        allowedScopes={['environment']}
        onCreated={onCreated}
        onCancel={vi.fn()}
      />,
    );

    await user.type(screen.getByLabelText('Name'), 'API_KEY');
    await user.type(screen.getByLabelText('Value'), 'x');
    await user.click(screen.getByRole('button', { name: 'Create secret' }));

    await waitFor(() => expect(client.getMutationCache().getAll()[0]?.state.status).toBe('error'));
    expect(client.getMutationCache().getAll()[0]?.state.error?.message).toBe(message);
    expect(onCreated).not.toHaveBeenCalled();
    expect(screen.getByLabelText('Name')).toHaveValue('API_KEY');
    expect(screen.getByRole('button', { name: 'Create secret' })).toBeEnabled();
  });

  it('InsertSecretDialog New secret inserts reference text on a plain input', async () => {
    const user = userEvent.setup();
    server.use(
      http.get('*/api/secrets', () =>
        HttpResponse.json({ success: true, data: { items: [], total: 0, page: 1, per_page: 100, total_pages: 1 } }),
      ),
      http.post('*/api/secrets', () => HttpResponse.json({ success: true, data: { secret: created, value: 'v' } })),
    );
    renderWithProviders(
      <>
        <SecretInsertProvider />
        <input aria-label="Host" />
      </>,
    );

    const host = screen.getByLabelText('Host');
    fireEvent.contextMenu(host, { shiftKey: true });
    await user.click(await screen.findByRole('button', { name: 'New secret' }));
    await user.type(await screen.findByLabelText('Name'), 'API_KEY');
    await user.type(screen.getByLabelText('Value'), 'x');
    await user.click(screen.getByRole('button', { name: 'Create secret' }));

    await waitFor(() => expect(host).toHaveValue('${secret:API_KEY}'));
  });
});
