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
import type { AIProviderConnection } from '../hooks/useAIProviderConnections';
import { EditAIProviderConnectionDialog } from './EditAIProviderConnectionDialog';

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

const connection = (over: Partial<AIProviderConnection> = {}): AIProviderConnection => ({
  id: 'ai1',
  name: 'prod-openai',
  providerType: 'openai',
  isDefault: false,
  enabled: true,
  hasApiKey: true,
  authMethod: 'api_key',
  createdAt: '2026-12-16T00:00:00Z',
  updatedAt: '2026-12-16T00:00:00Z',
  ...over,
});

const linked = connection({
  apiKeyLink: { secretId: 's1', name: 'OPENAI_KEY', version: 7, scope: 'global' },
});

const oauthLinked = connection({
  authMethod: 'oauth',
  oauth: {
    clientId: 'cid',
    deviceUrl: 'https://idp.example.com/device',
    tokenUrl: 'https://idp.example.com/token',
    hasClientSecret: true,
    clientSecretLink: { secretId: 's1', name: 'OPENAI_KEY', version: 7, scope: 'global' },
    connected: false,
    pending: false,
  },
});

const sent = vi.fn();

beforeEach(() => {
  sent.mockReset();
  grantPermissions(['settings.manage', 'secrets.view', 'secrets.use', 'secrets.manage', 'secrets.manage_global']);
  server.use(
    http.get('*/api/secrets', () =>
      HttpResponse.json({ success: true, data: { items: [secret], total: 1, page: 1, per_page: 100, total_pages: 1 } }),
    ),
    http.put('*/api/ai-providers/ai1', async ({ request }) => {
      sent(await request.json());
      return HttpResponse.json({ success: true, data: connection() });
    }),
  );
});

async function save(user: ReturnType<typeof userEvent.setup>) {
  await user.click(screen.getByRole('button', { name: 'Save' }));
  await waitFor(() => expect(sent).toHaveBeenCalledTimes(1));
  return sent.mock.calls[0]?.[0] as Record<string, unknown>;
}

describe('AI provider connection credential fields', () => {
  it('keeps the link when saving without touching the field', async () => {
    const user = userEvent.setup();
    renderWithProviders(<EditAIProviderConnectionDialog open onOpenChange={vi.fn()} connection={linked} />);

    const body = await save(user);

    expect(body).toMatchObject({ name: 'prod-openai', authMethod: 'api_key' });
    expect(Object.keys(body).filter((key) => key.startsWith('apiKey'))).toEqual([]);
    expect(body.oauth).not.toHaveProperty('clientSecret');
  });

  it('posts secretId when linked', async () => {
    const user = userEvent.setup();
    renderWithProviders(<EditAIProviderConnectionDialog open onOpenChange={vi.fn()} connection={connection()} />);

    await user.click(screen.getByRole('button', { name: 'From vault' }));
    await user.click(await screen.findByText('OPENAI_KEY'));
    const body = await save(user);

    expect(body.apiKeySecretId).toBe('s1');
    expect(body).not.toHaveProperty('apiKey');
    expect(body).not.toHaveProperty('apiKeyUnlink');
  });

  it('posts unlink when unlinked', async () => {
    const user = userEvent.setup();
    renderWithProviders(<EditAIProviderConnectionDialog open onOpenChange={vi.fn()} connection={linked} />);

    await user.click(screen.getByRole('button', { name: 'Unlink' }));
    const body = await save(user);

    expect(body.apiKeyUnlink).toBe(true);
    expect(body).not.toHaveProperty('apiKeySecretId');
  });

  it('shows the linked secret name and version', () => {
    renderWithProviders(<EditAIProviderConnectionDialog open onOpenChange={vi.fn()} connection={linked} />);

    expect(screen.getByDisplayValue('OPENAI_KEY · v7')).toBeDisabled();
  });

  it('trims a typed API key before sending it', async () => {
    const user = userEvent.setup();
    renderWithProviders(<EditAIProviderConnectionDialog open onOpenChange={vi.fn()} connection={connection()} />);

    await user.type(screen.getByLabelText('API key'), '  sk-123  ');
    const body = await save(user);

    expect(body.apiKey).toBe('sk-123');
    expect(body).not.toHaveProperty('apiKeySecretId');
  });

  it('shows that an own key is stored when the key is not linked', () => {
    renderWithProviders(<EditAIProviderConnectionDialog open onOpenChange={vi.fn()} connection={connection()} />);

    expect(screen.getByPlaceholderText('••••••••')).toBeInTheDocument();
  });

  it('shows no stored-key bullets when the connection has no key', () => {
    renderWithProviders(
      <EditAIProviderConnectionDialog open onOpenChange={vi.fn()} connection={connection({ hasApiKey: false })} />,
    );

    expect(screen.queryByPlaceholderText('••••••••')).not.toBeInTheDocument();
  });

  it('posts the OAuth client secret link under oauth and keeps it when untouched', async () => {
    const user = userEvent.setup();
    renderWithProviders(<EditAIProviderConnectionDialog open onOpenChange={vi.fn()} connection={oauthLinked} />);

    expect(screen.getByDisplayValue('OPENAI_KEY · v7')).toBeDisabled();
    const untouched = await save(user);
    expect(untouched.oauth).not.toHaveProperty('clientSecret');
    expect(untouched.oauth).not.toHaveProperty('clientSecretUnlink');
    expect(untouched.oauth).not.toHaveProperty('clientSecretSecretId');

    sent.mockReset();
    await user.click(screen.getByRole('button', { name: 'Unlink' }));
    const unlinked = await save(user);
    expect(unlinked.oauth).toMatchObject({ clientSecretUnlink: true });
  });
});
