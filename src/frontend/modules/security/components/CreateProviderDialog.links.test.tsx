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
import { CreateProviderDialog } from './CreateProviderDialog';

// The plugin's own ConfigForm is a bundle the host does not render here.
vi.mock('@core/plugins/PluginFormOutlet', () => ({ PluginFormOutlet: () => null }));

const secret = (id: string, name: string): Secret => ({
  id,
  name,
  kind: 'password',
  scope: 'global',
  version: 1,
  generated: false,
  system: false,
  createdAt: '2026-12-16T00:00:00Z',
  updatedAt: '2026-12-16T00:00:00Z',
  referenceCount: 0,
  autoApply: false,
  staleCount: 0,
});

const sent = vi.fn();

beforeEach(() => {
  sent.mockReset();
  grantPermissions([
    'identity_providers.manage',
    'secrets.view',
    'secrets.use',
    'secrets.manage',
    'secrets.manage_global',
  ]);
  server.use(
    http.get('*/api/secrets', () =>
      HttpResponse.json({
        success: true,
        data: {
          items: [secret('s1', 'IDP_CLIENT_SECRET'), secret('s2', 'IDP_API_TOKEN')],
          total: 2,
          page: 1,
          per_page: 100,
          total_pages: 1,
        },
      }),
    ),
    http.get('*/api/plugins/loader/identity-adapters', () =>
      HttpResponse.json({
        success: true,
        data: {
          oidc: {
            ProviderType: 'oidc',
            DisplayName: 'Corporate SSO',
            Capabilities: { OIDCRedirect: true, SAMLRedirect: false },
            ConfigSchema: [
              { key: 'client_id', label: 'Client ID', type: 'string' },
              { key: 'client_secret', label: 'Client secret', type: 'secret' },
              { key: 'api_token', label: 'API token', type: 'password' },
            ],
          },
        },
      }),
    ),
    http.post('*/api/identity-providers', async ({ request }) => {
      sent(await request.json());
      return HttpResponse.json({ success: true, data: { id: 'idp1', name: 'corp', providerType: 'oidc' } });
    }),
  );
});

describe('CreateProviderDialog vault links', () => {
  it('links the client secret and a settings field before the provider exists', async () => {
    const user = userEvent.setup();
    renderWithProviders(<CreateProviderDialog open onOpenChange={vi.fn()} />);
    await user.click(await screen.findByRole('button', { name: 'Corporate SSO' }));
    await user.type(screen.getByLabelText(/Name/), 'corp');

    await user.click(await screen.findByRole('button', { name: 'From vault: Client Secret' }));
    await user.click(await screen.findByText('IDP_CLIENT_SECRET'));
    await user.click(await screen.findByRole('button', { name: 'From vault: API token' }));
    await user.click(await screen.findByText('IDP_API_TOKEN'));

    await user.click(screen.getByRole('button', { name: 'Next' }));
    await user.click(await screen.findByRole('button', { name: 'Next' }));
    await user.click(await screen.findByRole('button', { name: 'Add Provider' }));

    await waitFor(() => expect(sent).toHaveBeenCalledTimes(1));
    const body = sent.mock.calls[0]?.[0] as Record<string, unknown>;
    expect(body.clientSecretSecretId).toBe('s1');
    expect(body.configLinks).toEqual({ api_token: 's2' });
    expect(body).not.toHaveProperty('clientSecret');
  });
});
