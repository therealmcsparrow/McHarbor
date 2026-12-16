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
import type { CommunicationChannel } from '../hooks/useNotificationChannels';
import { EditChannelDialog } from './EditChannelDialog';

// The plugin's own ConfigForm is a bundle the host does not render here.
vi.mock('@core/plugins/PluginFormOutlet', () => ({ PluginFormOutlet: () => null }));

const secret: Secret = {
  id: 's1',
  name: 'SMTP_PASSWORD',
  kind: 'password',
  scope: 'global',
  version: 3,
  generated: false,
  system: false,
  createdAt: '2026-12-16T00:00:00Z',
  updatedAt: '2026-12-16T00:00:00Z',
  referenceCount: 0,
  autoApply: false,
  staleCount: 0,
};

const channel = (over: Partial<CommunicationChannel> = {}): CommunicationChannel => ({
  id: 'ch1',
  name: 'ops-mail',
  channelType: 'mail',
  isDefault: false,
  enabled: true,
  config: { host: 'smtp.example.com' },
  createdAt: '2026-12-16T00:00:00Z',
  updatedAt: '2026-12-16T00:00:00Z',
  ...over,
});

const linked = channel({
  configLinks: { smtp_password: { secretId: 's1', name: 'SMTP_PASSWORD', version: 3, scope: 'global' } },
});

const sent = vi.fn();

beforeEach(() => {
  sent.mockReset();
  grantPermissions(['communications.manage', 'secrets.view', 'secrets.use', 'secrets.manage', 'secrets.manage_global']);
  server.use(
    http.get('*/api/secrets', () =>
      HttpResponse.json({ success: true, data: { items: [secret], total: 1, page: 1, per_page: 100, total_pages: 1 } }),
    ),
    http.get('*/api/itsm/channels', () => HttpResponse.json({ success: true, data: [] })),
    http.get('*/api/plugins/loader/notification-adapters', () =>
      HttpResponse.json({
        success: true,
        data: {
          mail: {
            ChannelType: 'mail',
            DisplayName: 'Mail',
            Capabilities: {},
            ConfigSchema: [
              { key: 'host', label: 'Host', type: 'string' },
              { key: 'smtp_password', label: 'SMTP password', type: 'secret' },
            ],
          },
        },
      }),
    ),
    http.put('*/api/communication-channels/ch1', async ({ request }) => {
      sent(await request.json());
      return HttpResponse.json({ success: true, data: channel() });
    }),
  );
});

async function save(user: ReturnType<typeof userEvent.setup>) {
  await user.click(screen.getByRole('button', { name: 'Save' }));
  await waitFor(() => expect(sent).toHaveBeenCalledTimes(1));
  return sent.mock.calls[0]?.[0] as Record<string, unknown>;
}

describe('communication channel plugin settings links', () => {
  it('links a settings field', async () => {
    const user = userEvent.setup();
    renderWithProviders(<EditChannelDialog open onOpenChange={vi.fn()} channel={channel()} />);

    await user.click(await screen.findByRole('button', { name: 'From vault: SMTP password' }));
    await user.click(await screen.findByText('SMTP_PASSWORD'));
    const body = await save(user);

    expect(body.configLinks).toEqual({ smtp_password: 's1' });
    expect(body).not.toHaveProperty('configUnlinks');
    expect(body.config).toEqual({ host: 'smtp.example.com' });
  });

  it('unlinks a settings field', async () => {
    const user = userEvent.setup();
    renderWithProviders(<EditChannelDialog open onOpenChange={vi.fn()} channel={linked} />);

    await user.click(await screen.findByRole('button', { name: 'Unlink' }));
    const body = await save(user);

    expect(body.configUnlinks).toEqual(['smtp_password']);
    expect(body).not.toHaveProperty('configLinks');
  });

  it('keeps the link when saving without touching it', async () => {
    const user = userEvent.setup();
    renderWithProviders(<EditChannelDialog open onOpenChange={vi.fn()} channel={linked} />);

    await screen.findByDisplayValue('SMTP_PASSWORD · v3');
    const body = await save(user);

    expect(body).not.toHaveProperty('configLinks');
    expect(body).not.toHaveProperty('configUnlinks');
    expect(body.config).not.toHaveProperty('smtp_password');
  });

  it('shows the linked secret name and version', async () => {
    renderWithProviders(<EditChannelDialog open onOpenChange={vi.fn()} channel={linked} />);

    expect(await screen.findByDisplayValue('SMTP_PASSWORD · v3')).toBeDisabled();
  });
});
