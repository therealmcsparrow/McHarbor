// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

import { screen, waitFor } from '@testing-library/react';
import userEvent from '@testing-library/user-event';
import { http, HttpResponse } from 'msw';
import { afterEach, describe, expect, it } from 'vitest';
import type { SecretSource } from '@resources/hooks/useSecretSources';
import { SecretSourcesTab } from './SecretSourcesTab';
import { grantPermissions } from '../../../../test/permissions';
import { clearPluginCapabilities, givePluginCapabilities } from '../../../../test/plugin-capabilities';
import { renderWithProviders } from '../../../../test/render';
import { server } from '../../../../test/server';

const source = (over: Partial<SecretSource>): SecretSource => ({
  id: 'src1',
  name: 'bao',
  providerType: 'vault',
  config: { address: 'https://bao.test' },
  credentialsSecretId: 'cred1',
  mode: 'copy',
  cacheTtlSeconds: 300,
  createdBy: 'u1',
  createdAt: '2026-12-18T00:00:00Z',
  updatedAt: '2026-12-18T00:00:00Z',
  available: true,
  ...over,
});

const vaultCapability = {
  plugin: 'demo-source',
  kind: 'secret-source',
  providerType: 'vault',
  labelKey: 'source.label',
  labelNs: 'demo_source',
  routes: { get: '/api/demo-source/get', test: '/api/demo-source/test' },
};

function serve(list: SecretSource[]) {
  server.use(http.get('*/api/secrets/sources', () => HttpResponse.json({ success: true, data: list })));
}

describe('SecretSourcesTab', () => {
  afterEach(() => clearPluginCapabilities());

  it('lists sources with their mode', async () => {
    grantPermissions(['secrets.view']);
    givePluginCapabilities([vaultCapability]);
    serve([source({}), source({ id: 'src2', name: 'infisical', mode: 'live' })]);
    renderWithProviders(<SecretSourcesTab />);
    expect(await screen.findByText('bao')).toBeInTheDocument();
    expect(screen.getByText('infisical')).toBeInTheDocument();
    expect(screen.getByText('Keep a sealed copy')).toBeInTheDocument();
    expect(screen.getByText('Fetch every time')).toBeInTheDocument();
  });

  it('gates adding a source on secrets.manage_global', async () => {
    grantPermissions(['secrets.view']);
    givePluginCapabilities([vaultCapability]);
    serve([]);
    renderWithProviders(<SecretSourcesTab />);
    const add = await screen.findByRole('button', { name: /add source/i });
    expect(add).toHaveAttribute('aria-disabled', 'true');
  });

  it('cannot add a source while no secrets plugin is installed', async () => {
    grantPermissions('*');
    serve([]);
    renderWithProviders(<SecretSourcesTab />);
    expect(await screen.findByText(/no secrets plugin is installed/i)).toBeInTheDocument();
    expect(screen.getByRole('button', { name: /add source/i })).toBeDisabled();
  });

  it('tests a source through its test route, in the source’s own environment', async () => {
    grantPermissions('*');
    givePluginCapabilities([vaultCapability]);
    serve([source({ environmentId: 'env-a' })]);
    let testedEnv: string | null = null;
    server.use(
      http.post('*/api/secrets/sources/src1/test', ({ request }) => {
        testedEnv = new URL(request.url).searchParams.get('env');
        return HttpResponse.json({ success: true, data: { ok: true } });
      }),
    );
    renderWithProviders(<SecretSourcesTab />);
    await userEvent.click(await screen.findByRole('button', { name: 'Test' }));
    await waitFor(() => expect(testedEnv).toBe('env-a'));
  });

  it('keeps a failed test reason behind the status error', async () => {
    grantPermissions(['secrets.view']);
    givePluginCapabilities([vaultCapability]);
    serve([source({ lastTestOk: false, lastTestCode: 'denied' })]);
    renderWithProviders(<SecretSourcesTab />);
    expect(await screen.findAllByText('Failed')).not.toHaveLength(0);
    expect(screen.queryByText(/refused the login/i)).not.toBeInTheDocument();
  });
});
