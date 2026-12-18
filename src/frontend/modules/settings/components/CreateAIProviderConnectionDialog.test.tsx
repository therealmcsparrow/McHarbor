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
import { CreateAIProviderConnectionDialog } from './CreateAIProviderConnectionDialog';

const secret: Secret = {
  id: 's1',
  name: 'OPENAI_KEY',
  kind: 'password',
  scope: 'global',
  version: 7,
  generated: false,
  system: false,
  createdAt: '2026-12-16T00:00:00Z',
  updatedAt: '2026-12-16T00:00:00Z',
  referenceCount: 0,
  autoApply: false,
  staleCount: 0,
};

const adapter = {
  ProviderType: 'sample',
  Slug: 'ai-provider-sample',
  DisplayName: 'Sample AI',
  Capabilities: {
    EncryptedCredentials: true,
    SupportsStreaming: true,
    SupportsTools: true,
    SupportsVision: false,
    ListModelsDynamic: false,
    SupportsOAuth: false,
  },
};

const created = vi.fn();

beforeEach(() => {
  created.mockReset();
  grantPermissions(['settings.manage', 'secrets.view', 'secrets.use', 'secrets.manage', 'secrets.manage_global']);
  server.use(
    http.get('*/api/plugins/loader/ai-adapters', () => HttpResponse.json({ success: true, data: { sample: adapter } })),
    http.get('*/api/ai-providers/oauth-defaults', () => HttpResponse.json({ success: true, data: {} })),
    http.get('*/api/secrets', () =>
      HttpResponse.json({ success: true, data: { items: [secret], total: 1, page: 1, per_page: 100, total_pages: 1 } }),
    ),
    http.post('*/api/ai-providers', async ({ request }) => {
      created(await request.json());
      return HttpResponse.json({ success: true, data: { id: 'ai1', name: 'prod', providerType: 'sample' } });
    }),
  );
});

async function openConfigStep(user: ReturnType<typeof userEvent.setup>) {
  renderWithProviders(<CreateAIProviderConnectionDialog open onOpenChange={vi.fn()} />);
  await user.click(await screen.findByRole('button', { name: /Sample AI/ }));
  await user.type(await screen.findByLabelText('Name'), 'prod');
}

async function submit(user: ReturnType<typeof userEvent.setup>) {
  await user.click(screen.getByRole('button', { name: 'Add provider' }));
  await waitFor(() => expect(created).toHaveBeenCalledTimes(1));
  return created.mock.calls[0]?.[0] as Record<string, unknown>;
}

describe('CreateAIProviderConnectionDialog credential fields', () => {
  it('creates the connection with the API key linked from the vault', async () => {
    const user = userEvent.setup();
    await openConfigStep(user);

    await user.click(screen.getByRole('button', { name: 'From vault' }));
    await user.click(await screen.findByText('OPENAI_KEY'));
    const body = await submit(user);

    expect(body).toMatchObject({ name: 'prod', providerType: 'sample', apiKeySecretId: 's1' });
    expect(body).not.toHaveProperty('apiKey');
  });

  it('creates the connection with a typed API key, trimmed, and no link', async () => {
    const user = userEvent.setup();
    await openConfigStep(user);

    await user.type(screen.getByLabelText('API key'), '  sk-123  ');
    const body = await submit(user);

    expect(body).toMatchObject({ name: 'prod', providerType: 'sample', apiKey: 'sk-123' });
    expect(body).not.toHaveProperty('apiKeySecretId');
  });

  it('creates the connection without a credential when none is given', async () => {
    const user = userEvent.setup();
    await openConfigStep(user);

    const body = await submit(user);

    expect(body).not.toHaveProperty('apiKey');
    expect(body).not.toHaveProperty('apiKeySecretId');
  });
});
