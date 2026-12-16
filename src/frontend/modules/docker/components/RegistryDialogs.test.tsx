// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

import { screen, waitFor } from '@testing-library/react';
import userEvent from '@testing-library/user-event';
import { http, HttpResponse } from 'msw';
import { beforeEach, describe, expect, it, vi } from 'vitest';
import type { Secret } from '@core/types/secrets';
import { grantPermissions } from '../../../test/permissions';
import { renderWithProviders } from '../../../test/render';
import { server } from '../../../test/server';
import type { Registry } from '../hooks/useRegistries';
import { AddRegistryDialog, EditRegistryDialog } from './RegistryDialogs';

const secret: Secret = {
  id: 's1',
  name: 'REGISTRY_PASSWORD',
  kind: 'password',
  scope: 'global',
  version: 4,
  generated: false,
  system: false,
  createdAt: '2026-12-16T00:00:00Z',
  updatedAt: '2026-12-16T00:00:00Z',
  referenceCount: 0,
  autoApply: false,
  staleCount: 0,
};

const registry = (over: Partial<Registry> = {}): Registry => ({
  id: 'r1',
  name: 'hub',
  url: 'https://registry.example.com',
  username: 'ci',
  passwordLink: null,
  isDefault: false,
  createdAt: '2026-12-16T00:00:00Z',
  updatedAt: '2026-12-16T00:00:00Z',
  ...over,
});

const linked = registry({
  passwordLink: { secretId: 's1', name: 'REGISTRY_PASSWORD', version: 4, scope: 'global' },
});

const sent = vi.fn();

beforeEach(() => {
  sent.mockReset();
  grantPermissions(['secrets.view', 'secrets.use', 'secrets.manage', 'secrets.manage_global']);
  server.use(
    http.get('*/api/secrets', () =>
      HttpResponse.json({ success: true, data: { items: [secret], total: 1, page: 1, per_page: 100, total_pages: 1 } }),
    ),
    http.put('*/api/registries/r1', async ({ request }) => {
      sent(await request.json());
      return HttpResponse.json({ success: true, data: registry() });
    }),
    http.post('*/api/registries', async ({ request }) => {
      sent(await request.json());
      return HttpResponse.json({ success: true, data: registry() });
    }),
  );
});

async function save(user: ReturnType<typeof userEvent.setup>) {
  await user.click(screen.getByRole('button', { name: 'Save' }));
  await waitFor(() => expect(sent).toHaveBeenCalledTimes(1));
  return sent.mock.calls[0]?.[0] as Record<string, unknown>;
}

describe('registry password field', () => {
  it('keeps the link when saving without touching the field', async () => {
    const user = userEvent.setup();
    renderWithProviders(<EditRegistryDialog open onOpenChange={vi.fn()} registry={linked} />);

    const body = await save(user);

    expect(body).toMatchObject({ name: 'hub', url: 'https://registry.example.com', username: 'ci' });
    expect(Object.keys(body).filter((key) => key.startsWith('password'))).toEqual([]);
  });

  it('posts secretId when linked', async () => {
    const user = userEvent.setup();
    renderWithProviders(<EditRegistryDialog open onOpenChange={vi.fn()} registry={registry()} />);

    await user.click(screen.getByRole('button', { name: 'From vault' }));
    await user.click(await screen.findByText('REGISTRY_PASSWORD'));
    const body = await save(user);

    expect(body.passwordSecretId).toBe('s1');
    expect(body).not.toHaveProperty('password');
    expect(body).not.toHaveProperty('passwordUnlink');
  });

  it('posts unlink when unlinked', async () => {
    const user = userEvent.setup();
    renderWithProviders(<EditRegistryDialog open onOpenChange={vi.fn()} registry={linked} />);

    await user.click(screen.getByRole('button', { name: 'Unlink' }));
    const body = await save(user);

    expect(body.passwordUnlink).toBe(true);
    expect(body).not.toHaveProperty('password');
    expect(body).not.toHaveProperty('passwordSecretId');
  });

  it('shows the linked secret name and version', () => {
    renderWithProviders(<EditRegistryDialog open onOpenChange={vi.fn()} registry={linked} />);

    expect(screen.getByDisplayValue('REGISTRY_PASSWORD · v4')).toBeDisabled();
  });

  it('posts a typed password as an own value when adding', async () => {
    const user = userEvent.setup();
    renderWithProviders(<AddRegistryDialog open onOpenChange={vi.fn()} />);

    const [nameInput, urlInput] = screen.getAllByRole('textbox');
    await user.type(nameInput as HTMLElement, 'hub');
    await user.type(urlInput as HTMLElement, 'https://r.example.com');
    await user.type(screen.getByLabelText('Password'), 'hunter2');
    await user.click(screen.getByRole('button', { name: 'Create' }));
    await waitFor(() => expect(sent).toHaveBeenCalledTimes(1));

    expect(sent.mock.calls[0]?.[0]).toMatchObject({ password: 'hunter2' });
    expect(sent.mock.calls[0]?.[0]).not.toHaveProperty('passwordSecretId');
  });
});
