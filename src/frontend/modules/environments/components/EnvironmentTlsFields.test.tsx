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
import type { EnvironmentInfo } from '../hooks/useEnvironments';
import { EditEnvironmentDialog } from './EditEnvironmentDialog';

const secret: Secret = {
  id: 's1',
  name: 'PROD_CA',
  kind: 'cert',
  scope: 'global',
  version: 2,
  generated: false,
  system: false,
  createdAt: '2026-12-20T00:00:00Z',
  updatedAt: '2026-12-20T00:00:00Z',
  referenceCount: 0,
  autoApply: false,
  staleCount: 0,
};

const env = (over: Partial<EnvironmentInfo> = {}): EnvironmentInfo => ({
  id: 'e1',
  name: 'tls-host',
  connectionType: 'tls',
  host: 'daemon.example.com',
  port: 2376,
  tlsCa: '[encrypted]',
  dockerVersion: null,
  isDefault: false,
  isActive: true,
  lastConnected: null,
  runtime: 'docker',
  location: null,
  scheduledUpdateCheckEnabled: false,
  automaticImagePruningEnabled: false,
  trackContainerEventsEnabled: false,
  collectContainerMetricsEnabled: false,
  highlightContainerChangesEnabled: false,
  dockerDiskUsageNotificationsEnabled: false,
  dockerDiskUsageThresholdPercent: 80,
  dockerDiskUsageUseGlobalDefault: true,
  timezone: 'UTC',
  logRetentionDays: 30,
  containerPruneEnabled: false,
  containerPruneStoppedDays: 7,
  imagePruneDanglingOnly: true,
  autoUpdateEnabled: false,
  autoUpdateWindowStart: '02:00',
  autoUpdateWindowEnd: '04:00',
  autoUpdateDays: '',
  metricRetentionHours: 24,
  ...over,
});

const linked = env({ tlsCa: '', tlsCaLink: { secretId: 's1', name: 'PROD_CA', version: 2, scope: 'global' } });

const sent = vi.fn();

beforeEach(() => {
  sent.mockReset();
  grantPermissions(['environments.manage', 'secrets.view', 'secrets.use', 'secrets.manage', 'secrets.manage_global']);
  server.use(
    http.get('*/api/secrets', () =>
      HttpResponse.json({ success: true, data: { items: [secret], total: 1, page: 1, per_page: 100, total_pages: 1 } }),
    ),
    http.put('*/api/environments/e1', async ({ request }) => {
      sent(await request.json());
      return HttpResponse.json({ success: true, data: env() });
    }),
  );
});

async function save(user: ReturnType<typeof userEvent.setup>) {
  await user.click(screen.getByRole('button', { name: 'Save' }));
  await waitFor(() => expect(sent).toHaveBeenCalledTimes(1));
  return sent.mock.calls[0]?.[0] as Record<string, unknown>;
}

const tlsKeys = (body: Record<string, unknown>) => Object.keys(body).filter((key) => key.startsWith('tls'));

describe('environment TLS fields', () => {
  it('sends no TLS field when none was touched, so a stored PEM or link stays', async () => {
    const user = userEvent.setup();
    renderWithProviders(<EditEnvironmentDialog open onOpenChange={vi.fn()} env={linked} />);

    const body = await save(user);

    expect(tlsKeys(body)).toEqual([]);
  });

  it('links the CA to a vault secret by id, with no value beside it', async () => {
    const user = userEvent.setup();
    renderWithProviders(<EditEnvironmentDialog open onOpenChange={vi.fn()} env={env()} />);

    const [caFromVault] = screen.getAllByRole('button', { name: 'From vault' });
    await user.click(caFromVault as HTMLElement);
    await user.click(await screen.findByText('PROD_CA'));
    const body = await save(user);

    expect(body.tlsCaSecretId).toBe('s1');
    expect(tlsKeys(body)).toEqual(['tlsCaSecretId']);
  });

  it('shows the linked secret and sends an unlink when it is removed', async () => {
    const user = userEvent.setup();
    renderWithProviders(<EditEnvironmentDialog open onOpenChange={vi.fn()} env={linked} />);

    expect(screen.getByDisplayValue('PROD_CA · v2')).toBeDisabled();
    await user.click(screen.getByRole('button', { name: 'Unlink' }));
    const body = await save(user);

    expect(tlsKeys(body)).toEqual(['tlsCaUnlink']);
    expect(body.tlsCaUnlink).toBe(true);
  });

  it('says an own value is stored without showing it', () => {
    renderWithProviders(<EditEnvironmentDialog open onOpenChange={vi.fn()} env={env()} />);

    expect(screen.getByPlaceholderText('A value is stored. Type to replace it, or link a vault secret.')).toBeTruthy();
    expect(screen.queryByDisplayValue('[encrypted]')).toBeNull();
  });

  it('offers no TLS fields on a socket environment', () => {
    renderWithProviders(
      <EditEnvironmentDialog open onOpenChange={vi.fn()} env={env({ connectionType: 'socket', tlsCa: undefined })} />,
    );

    expect(screen.queryByRole('region', { name: 'TLS certificates' })).toBeNull();
    expect(screen.queryByRole('button', { name: 'From vault' })).toBeNull();
  });
});
