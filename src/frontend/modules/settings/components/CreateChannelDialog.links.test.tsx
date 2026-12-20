// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

import { useEffect } from 'react';
import { screen, waitFor } from '@testing-library/react';
import userEvent from '@testing-library/user-event';
import { http, HttpResponse } from 'msw';
import { beforeEach, describe, expect, it, vi } from 'vitest';
import type { Secret } from '@core/types/secrets';
import { grantPermissions } from '../../../test/permissions';
import { renderWithProviders } from '../../../test/render';
import { server } from '../../../test/server';
import { CreateChannelDialog } from './CreateChannelDialog';

type OutletProps = {
  kind: string;
  value: Record<string, string>;
  onChange: (next: Record<string, string>) => void;
  onError?: (field: string, message: string | null) => void;
};

// Stands in for the plugin's ConfigForm: a name input, and a password it reports as required while empty.
function FakeConfigForm({ value, onChange, onError }: OutletProps) {
  const missing = !value.smtp_password;
  // The dialog passes a fresh onError each render, so only a change of the field re-reports.
  // eslint-disable-next-line react-hooks/exhaustive-deps
  useEffect(() => onError?.('smtp_password', missing ? 'required' : null), [missing]);
  return (
    <input
      aria-label="Channel name"
      value={value.name ?? ''}
      onChange={(e) => onChange({ ...value, name: e.target.value })}
    />
  );
}

vi.mock('@core/plugins/PluginFormOutlet', () => ({
  PluginFormOutlet: (props: OutletProps) => (props.kind === 'config_form' ? <FakeConfigForm {...props} /> : null),
}));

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

const sent = vi.fn();

beforeEach(() => {
  sent.mockReset();
  grantPermissions(['communications.manage', 'secrets.view', 'secrets.use', 'secrets.manage', 'secrets.manage_global']);
  server.use(
    http.get('*/api/secrets', () =>
      HttpResponse.json({ success: true, data: { items: [secret], total: 1, page: 1, per_page: 100, total_pages: 1 } }),
    ),
    http.get('*/api/plugins/loader/notification-adapters', () =>
      HttpResponse.json({
        success: true,
        data: {
          mail: {
            ChannelType: 'mail',
            DisplayName: 'Mail relay',
            Capabilities: {},
            ConfigSchema: [
              { key: 'host', label: 'Host', type: 'string' },
              { key: 'smtp_password', label: 'SMTP password', type: 'secret' },
            ],
          },
        },
      }),
    ),
    http.post('*/api/communication-channels', async ({ request }) => {
      sent(await request.json());
      return HttpResponse.json({ success: true, data: { id: 'ch1' } });
    }),
  );
});

describe('CreateChannelDialog vault links', () => {
  it('links a settings field while creating, so the password need not be typed', async () => {
    const user = userEvent.setup();
    renderWithProviders(<CreateChannelDialog open onOpenChange={vi.fn()} />);
    await user.click(await screen.findByRole('button', { name: /Mail relay/ }));
    await user.type(screen.getByLabelText('Channel name'), 'ops-mail');

    const add = screen.getByRole('button', { name: 'Add Communication' });
    expect(add).toBeDisabled();

    await user.click(await screen.findByRole('button', { name: 'From vault: SMTP password' }));
    await user.click(await screen.findByText('SMTP_PASSWORD'));
    await waitFor(() => expect(add).toBeEnabled());
    await user.click(add);

    await waitFor(() => expect(sent).toHaveBeenCalledTimes(1));
    const body = sent.mock.calls[0]?.[0] as Record<string, unknown>;
    expect(body.name).toBe('ops-mail');
    expect(body.configLinks).toEqual({ smtp_password: 's1' });
    expect(body.config).toEqual({});
  });
});
