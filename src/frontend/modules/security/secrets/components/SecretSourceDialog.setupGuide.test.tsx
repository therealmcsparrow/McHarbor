// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

import { screen } from '@testing-library/react';
import userEvent from '@testing-library/user-event';
import { http, HttpResponse } from 'msw';
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest';
import type { SecretSource } from '@resources/hooks/useSecretSources';
import { SecretSourceDialog } from './SecretSourceDialog';
import { grantPermissions } from '../../../../test/permissions';
import { clearPluginCapabilities, givePluginCapabilities } from '../../../../test/plugin-capabilities';
import { renderWithProviders } from '../../../../test/render';
import { server } from '../../../../test/server';

const forms = vi.hoisted(() => ({
  list: [] as { resource: string; kind: string; key: string; plugin_slug: string }[],
}));

vi.mock('@core/plugins/loader', async (original) => ({
  ...(await original<object>()),
  usePluginForms: () => forms.list,
}));
vi.mock('@core/plugins/PluginFormOutlet', () => ({
  PluginFormOutlet: ({ kind, keyName }: { kind: string; keyName: string }) => <p>{`plugin ${kind} ${keyName}`}</p>,
}));

const source: SecretSource = {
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
};

const slot = (kind: string, key: string) => ({
  resource: 'secret_source',
  kind,
  key,
  plugin_slug: `demo-${key}`,
});

const open = () => renderWithProviders(<SecretSourceDialog open source={source} onOpenChange={vi.fn()} />);

describe('the setup guide in the external source dialog', () => {
  beforeEach(() => {
    grantPermissions('*');
    givePluginCapabilities([
      {
        plugin: 'demo-source',
        kind: 'secret-source',
        providerType: 'vault',
        labelKey: 'source.label',
        labelNs: 'demo_source',
        routes: { get: '/api/demo-source/get', test: '/api/demo-source/test' },
      },
    ]);
    server.use(
      http.get('*/api/secrets', () => HttpResponse.json({ success: true, data: [] })),
      http.get('*/api/environments', () => HttpResponse.json({ success: true, data: [] })),
    );
  });
  afterEach(() => clearPluginCapabilities());

  it('opens and closes next to the form', async () => {
    forms.list = [slot('config_form', 'vault'), slot('setup_guide', 'vault')];
    open();
    expect(screen.getByText('plugin config_form vault')).toBeInTheDocument();
    expect(screen.queryByText('plugin setup_guide vault')).not.toBeInTheDocument();

    await userEvent.click(screen.getByRole('button', { name: 'Setup guide' }));
    expect(screen.getByText('plugin setup_guide vault')).toBeInTheDocument();
    expect(screen.getByText('plugin config_form vault')).toBeInTheDocument();

    await userEvent.click(screen.getByRole('button', { name: 'Hide guide' }));
    expect(screen.queryByText('plugin setup_guide vault')).not.toBeInTheDocument();
  });

  it('has no button when the chosen provider ships no guide', () => {
    forms.list = [slot('config_form', 'vault'), slot('setup_guide', 'keeper')];
    open();
    expect(screen.getByText('plugin config_form vault')).toBeInTheDocument();
    expect(screen.queryByRole('button', { name: 'Setup guide' })).not.toBeInTheDocument();
  });
});
