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
import type { IdentityProvider } from '../hooks/useIdentityProviders';
import { EditProviderDialog } from './EditProviderDialog';

type OutletProps = {
  kind: string;
  value: Record<string, string>;
  onChange: (next: Record<string, string>) => void;
};

// Stands in for a plugin's ConfigForm: one client secret input that writes into the shared config map.
vi.mock('@core/plugins/PluginFormOutlet', () => ({
  PluginFormOutlet: ({ kind, value, onChange }: OutletProps) =>
    kind === 'config_form' ? (
      <input
        aria-label="Plugin client secret"
        value={value.client_secret ?? ''}
        onChange={(evt) => onChange({ ...value, client_secret: evt.target.value })}
      />
    ) : null,
}));

const secret: Secret = {
  id: 's1',
  name: 'IDP_CLIENT_SECRET',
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
};

const provider = (over: Partial<IdentityProvider> = {}): IdentityProvider => ({
  id: 'idp1',
  name: 'corp-sso',
  providerType: 'oidc',
  enabled: true,
  clientId: 'client',
  scopes: 'openid',
  autoProvision: false,
  groupMappingEnabled: false,
  groupMappings: [],
  autoImportGroups: false,
  clientSecretLink: null,
  createdAt: '2026-12-16T00:00:00Z',
  updatedAt: '2026-12-16T00:00:00Z',
  ...over,
});

const linked = provider({
  clientSecretLink: { secretId: 's1', name: 'IDP_CLIENT_SECRET', version: 2, scope: 'global' },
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
      HttpResponse.json({ success: true, data: { items: [secret], total: 1, page: 1, per_page: 100, total_pages: 1 } }),
    ),
    http.get('*/api/plugins/loader/identity-adapters', () => HttpResponse.json({ success: true, data: {} })),
    http.put('*/api/identity-providers/idp1', async ({ request }) => {
      sent(await request.json());
      return HttpResponse.json({ success: true, data: provider() });
    }),
  );
});

async function save(user: ReturnType<typeof userEvent.setup>) {
  await user.click(screen.getByRole('button', { name: 'Save' }));
  await waitFor(() => expect(sent).toHaveBeenCalledTimes(1));
  return sent.mock.calls[0]?.[0] as Record<string, unknown>;
}

describe('identity provider client secret', () => {
  it('keeps the link when saving without touching the field', async () => {
    const user = userEvent.setup();
    renderWithProviders(<EditProviderDialog open onOpenChange={vi.fn()} provider={linked} />);

    const body = await save(user);

    expect(Object.keys(body).filter((key) => key.startsWith('clientSecret'))).toEqual([]);
  });

  it('posts secretId when linked', async () => {
    const user = userEvent.setup();
    renderWithProviders(<EditProviderDialog open onOpenChange={vi.fn()} provider={linked} />);

    await user.click(screen.getByRole('button', { name: 'Unlink' }));
    await user.click(screen.getByRole('button', { name: 'From vault: Client Secret' }));
    await user.click(await screen.findByText('IDP_CLIENT_SECRET'));
    const body = await save(user);

    expect(body.clientSecretSecretId).toBe('s1');
    expect(body).not.toHaveProperty('clientSecret');
    expect(body).not.toHaveProperty('clientSecretUnlink');
  });

  it('posts unlink when unlinked', async () => {
    const user = userEvent.setup();
    renderWithProviders(<EditProviderDialog open onOpenChange={vi.fn()} provider={linked} />);

    await user.click(screen.getByRole('button', { name: 'Unlink' }));
    const body = await save(user);

    expect(body.clientSecretUnlink).toBe(true);
    expect(body).not.toHaveProperty('clientSecretSecretId');
  });

  it('shows the linked secret name and version', () => {
    renderWithProviders(<EditProviderDialog open onOpenChange={vi.fn()} provider={linked} />);

    expect(screen.getByDisplayValue('IDP_CLIENT_SECRET · v2')).toBeDisabled();
  });

  it('links a credential from the host block', async () => {
    const user = userEvent.setup();
    renderWithProviders(<EditProviderDialog open onOpenChange={vi.fn()} provider={provider()} />);

    await user.click(await screen.findByRole('button', { name: 'From vault: Client Secret' }));
    await user.click(await screen.findByText('IDP_CLIENT_SECRET'));
    const body = await save(user);

    expect(body.clientSecretSecretId).toBe('s1');
    expect(body).not.toHaveProperty('clientSecret');
  });

  it('unlink from the host block leaves no value input behind', async () => {
    const user = userEvent.setup();
    renderWithProviders(<EditProviderDialog open onOpenChange={vi.fn()} provider={linked} />);

    await user.click(screen.getByRole('button', { name: 'Unlink' }));

    expect(screen.queryByLabelText('Client Secret')).not.toBeInTheDocument();
    expect(screen.getByRole('button', { name: 'From vault: Client Secret' })).toBeInTheDocument();
    expect(screen.getByRole('button', { name: 'New secret: Client Secret' })).toBeInTheDocument();
    expect((await save(user)).clientSecretUnlink).toBe(true);
  });

  it('hides the block when the plugin schema declares no client secret', async () => {
    server.use(
      http.get('*/api/plugins/loader/identity-adapters', () =>
        HttpResponse.json({
          success: true,
          data: {
            oidc: {
              ProviderType: 'oidc',
              DisplayName: 'OIDC',
              Capabilities: {},
              ConfigSchema: [{ key: 'issuer_url', type: 'string' }],
            },
          },
        }),
      ),
    );
    renderWithProviders(<EditProviderDialog open onOpenChange={vi.fn()} provider={provider()} />);

    await screen.findByText('OIDC');
    expect(screen.queryByRole('button', { name: /^From vault/ })).not.toBeInTheDocument();
  });

  it('sends a ${secret:NAME} typed in the plugin form unchanged', async () => {
    const user = userEvent.setup();
    renderWithProviders(<EditProviderDialog open onOpenChange={vi.fn()} provider={provider()} />);

    fireEvent.change(screen.getByLabelText('Plugin client secret'), {
      target: { value: '${secret:IDP_CLIENT_SECRET}' },
    });
    const body = await save(user);

    expect(body.config).toMatchObject({ client_secret: '${secret:IDP_CLIENT_SECRET}' });
    expect(body).not.toHaveProperty('clientSecretSecretId');
  });
});

describe('identity provider plugin settings links', () => {
  const withSchema = () =>
    server.use(
      http.get('*/api/plugins/loader/identity-adapters', () =>
        HttpResponse.json({
          success: true,
          data: {
            oidc: {
              ProviderType: 'oidc',
              DisplayName: 'OIDC',
              Capabilities: {},
              ConfigSchema: [
                { key: 'client_secret', label: 'Client Secret', type: 'secret' },
                { key: 'api_token', label: 'API token', type: 'secret' },
                { key: 'issuer_url', label: 'Issuer', type: 'string' },
              ],
            },
          },
        }),
      ),
    );
  const withTokenLink = provider({
    config: { issuer_url: 'https://idp' },
    configLinks: { api_token: { secretId: 's1', name: 'IDP_CLIENT_SECRET', version: 2, scope: 'global' } },
  });

  it('links a settings field', async () => {
    const user = userEvent.setup();
    withSchema();
    renderWithProviders(<EditProviderDialog open onOpenChange={vi.fn()} provider={provider()} />);

    await user.click(await screen.findByRole('button', { name: 'From vault: API token' }));
    await user.click(await screen.findByText('IDP_CLIENT_SECRET'));
    const body = await save(user);

    expect(body.configLinks).toEqual({ api_token: 's1' });
    expect(body).not.toHaveProperty('configUnlinks');
    expect(body.config).not.toHaveProperty('api_token');
  });

  it('keeps the column client secret out of the settings links', async () => {
    withSchema();
    renderWithProviders(<EditProviderDialog open onOpenChange={vi.fn()} provider={provider()} />);

    await screen.findByRole('button', { name: 'From vault: API token' });
    expect(screen.getAllByRole('button', { name: /^From vault/ })).toHaveLength(2);
  });

  it('unlinks a settings field', async () => {
    const user = userEvent.setup();
    withSchema();
    renderWithProviders(<EditProviderDialog open onOpenChange={vi.fn()} provider={withTokenLink} />);

    await user.click(await screen.findByRole('button', { name: 'Unlink' }));
    const body = await save(user);

    expect(body.configUnlinks).toEqual(['api_token']);
    expect(body).not.toHaveProperty('configLinks');
  });

  it('keeps the link when saving without touching it', async () => {
    const user = userEvent.setup();
    withSchema();
    renderWithProviders(<EditProviderDialog open onOpenChange={vi.fn()} provider={withTokenLink} />);

    await screen.findByDisplayValue('IDP_CLIENT_SECRET · v2');
    const body = await save(user);

    expect(body).not.toHaveProperty('configLinks');
    expect(body).not.toHaveProperty('configUnlinks');
    expect(body.config).not.toHaveProperty('api_token');
  });

  it('shows the linked secret name and version', async () => {
    withSchema();
    renderWithProviders(<EditProviderDialog open onOpenChange={vi.fn()} provider={withTokenLink} />);

    expect(await screen.findByDisplayValue('IDP_CLIENT_SECRET · v2')).toBeDisabled();
  });
});
