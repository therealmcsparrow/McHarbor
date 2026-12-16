// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

import { screen, within } from '@testing-library/react';
import userEvent from '@testing-library/user-event';
import { http, HttpResponse } from 'msw';
import type { UseMutationResult } from '@tanstack/react-query';
import { beforeEach, describe, expect, it, vi } from 'vitest';
import type { CreateRepoInput } from '@resources/hooks/useGitRepos';
import type { Secret } from '@core/types/secrets';
import { grantPermissions } from '../../../test/permissions';
import { renderWithProviders } from '../../../test/render';
import { server } from '../../../test/server';
import { CreateRepoDialog } from './CreateRepoDialog';

const secret = (id: string, name: string): Secret => ({
  id,
  name,
  kind: 'password',
  scope: 'global',
  version: 2,
  generated: false,
  system: false,
  createdAt: '2026-12-16T00:00:00Z',
  updatedAt: '2026-12-16T00:00:00Z',
  referenceCount: 0,
  autoApply: false,
  staleCount: 0,
});

class NoopResizeObserver {
  observe() {}
  unobserve() {}
  disconnect() {}
}
globalThis.ResizeObserver ??= NoopResizeObserver as unknown as typeof ResizeObserver;

const mutate = vi.fn();
// eslint-disable-next-line mcharbor/no-restricted-syntax -- unavoidable cast: the dialog reads only mutate and isPending
const createRepo = { mutate, isPending: false } as unknown as UseMutationResult<unknown, Error, CreateRepoInput>;

beforeEach(() => {
  mutate.mockReset();
  grantPermissions(['git.manage', 'secrets.view', 'secrets.use', 'secrets.manage', 'secrets.manage_global']);
  const items = [secret('s1', 'GIT_TOKEN'), secret('s2', 'GIT_PASSPHRASE'), secret('s3', 'FORGE_API')];
  server.use(
    http.get('*/api/secrets', () =>
      HttpResponse.json({ success: true, data: { items, total: 3, page: 1, per_page: 100, total_pages: 1 } }),
    ),
  );
});

async function fillBasics(user: ReturnType<typeof userEvent.setup>, authLabel: string) {
  await user.type(screen.getByPlaceholderText('my-project'), 'infra');
  await user.type(screen.getByPlaceholderText('https://github.com/user/repo.git'), 'https://github.com/o/r.git');
  await user.click(screen.getByRole('button', { name: 'Authentication' }));
  await user.click(await screen.findByRole('button', { name: authLabel }));
}

async function pickFromVault(user: ReturnType<typeof userEvent.setup>, index: number, name: string) {
  await user.click(screen.getAllByRole('button', { name: 'From vault' })[index] as HTMLElement);
  const dialogs = await screen.findAllByRole('dialog');
  await user.click(await within(dialogs[dialogs.length - 1] as HTMLElement).findByText(name));
}

function posted(): Record<string, unknown> {
  expect(mutate).toHaveBeenCalledTimes(1);
  return mutate.mock.calls[0]?.[0] as Record<string, unknown>;
}

describe('git repository credential fields', () => {
  it('posts secretId when linked', async () => {
    const user = userEvent.setup();
    renderWithProviders(<CreateRepoDialog open onOpenChange={vi.fn()} createRepo={createRepo} />);

    await fillBasics(user, 'Access token');
    await pickFromVault(user, 0, 'GIT_TOKEN');
    await user.click(screen.getByRole('button', { name: 'Add Repository' }));

    const body = posted();
    expect(body.credentialRefSecretId).toBe('s1');
    expect(body).not.toHaveProperty('credentialRef');
  });

  it('links the key passphrase and the API token separately for an SSH repository', async () => {
    const user = userEvent.setup();
    renderWithProviders(<CreateRepoDialog open onOpenChange={vi.fn()} createRepo={createRepo} />);

    await fillBasics(user, 'SSH key');
    await user.type(screen.getByLabelText('Private key'), '-----BEGIN KEY-----');
    await pickFromVault(user, 1, 'GIT_PASSPHRASE');
    await pickFromVault(user, 1, 'FORGE_API');
    await user.type(screen.getByLabelText('Pinned host keys'), 'github.com ssh-ed25519 AAAA');
    await user.click(screen.getByRole('button', { name: 'Add Repository' }));

    const body = posted();
    expect(body).toMatchObject({
      credentialRef: '-----BEGIN KEY-----',
      sshPassphraseSecretId: 's2',
      apiTokenSecretId: 's3',
    });
    expect(body).not.toHaveProperty('sshPassphrase');
    expect(body).not.toHaveProperty('apiToken');
    expect(body).not.toHaveProperty('credentialRefSecretId');
  });

  it('trims a typed API token before sending it', async () => {
    const user = userEvent.setup();
    renderWithProviders(<CreateRepoDialog open onOpenChange={vi.fn()} createRepo={createRepo} />);

    await fillBasics(user, 'SSH key');
    await user.type(screen.getByLabelText('Private key'), '-----BEGIN KEY-----');
    await user.type(screen.getByLabelText('API token (optional)'), '  forge-token  ');
    await user.type(screen.getByLabelText('Pinned host keys'), 'github.com ssh-ed25519 AAAA');
    await user.click(screen.getByRole('button', { name: 'Add Repository' }));

    expect(posted().apiToken).toBe('forge-token');
  });

  it('posts a typed token as an own value and never with a SecretId', async () => {
    const user = userEvent.setup();
    renderWithProviders(<CreateRepoDialog open onOpenChange={vi.fn()} createRepo={createRepo} />);

    await fillBasics(user, 'Access token');
    await user.type(screen.getByLabelText('Access token', { selector: 'input' }), 'ghp_x');
    await user.click(screen.getByRole('button', { name: 'Add Repository' }));

    const body = posted();
    expect(body.credentialRef).toBe('ghp_x');
    expect(body).not.toHaveProperty('credentialRefSecretId');
  });

  it('omits an untouched credential field entirely', async () => {
    const user = userEvent.setup();
    renderWithProviders(<CreateRepoDialog open onOpenChange={vi.fn()} createRepo={createRepo} />);

    await fillBasics(user, 'Access token');
    await user.click(screen.getByRole('button', { name: 'Add Repository' }));

    const body = posted();
    expect(Object.keys(body).filter((key) => key.startsWith('credentialRef'))).toEqual([]);
  });

  it('drops a typed credential when the authentication type changes', async () => {
    const user = userEvent.setup();
    renderWithProviders(<CreateRepoDialog open onOpenChange={vi.fn()} createRepo={createRepo} />);

    await fillBasics(user, 'Access token');
    await user.type(screen.getByLabelText('Access token', { selector: 'input' }), 'ghp_x');
    await user.click(screen.getByRole('button', { name: 'Authentication' }));
    await user.click(await screen.findByRole('button', { name: 'None (public repository)' }));
    await user.click(screen.getByRole('button', { name: 'Add Repository' }));

    expect(posted()).not.toHaveProperty('credentialRef');
  });
});
