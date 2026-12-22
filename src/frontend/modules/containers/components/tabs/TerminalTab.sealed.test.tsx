// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

import { screen, waitFor, within } from '@testing-library/react';
import userEvent from '@testing-library/user-event';
import { http, HttpResponse } from 'msw';
import { beforeEach, describe, expect, it, vi } from 'vitest';
import { grantPermissions } from '../../../../test/permissions';
import { renderWithProviders } from '../../../../test/render';
import { server } from '../../../../test/server';
import { TerminalTab } from './TerminalTab';

const connect = vi.fn();

vi.mock('@resources/components/XTermPanel', () => ({
  useXTerm: () => ({ termRef: { current: null }, connected: false, connect, disconnect: vi.fn() }),
}));

function serve(mounts: Array<Record<string, unknown>>) {
  server.use(
    http.post('*/api/containers/c1/shells', () => HttpResponse.json({ success: true, data: [] })),
    http.get('*/api/containers/c1', () =>
      HttpResponse.json({
        success: true,
        data: {
          Id: 'c1',
          Name: '/web',
          Names: ['/web'],
          Image: 'nginx:1',
          Config: { Image: 'nginx:1', Labels: {} },
          Mounts: mounts,
        },
      }),
    ),
    http.post('*/api/auth/sudo', () =>
      HttpResponse.json({ success: true, data: { expiresAt: '2026-12-21T00:00:00Z', expiresIn: 300 } }),
    ),
  );
}

const sealedMount = { Type: 'volume', Name: 'mcharbor-secrets-own1', Destination: '/run/secrets' };

describe('TerminalTab on a container with a sealed mount', () => {
  beforeEach(() => connect.mockReset());

  it('connects as root, once, only after the step-up, and a plain Connect never asks for root', async () => {
    grantPermissions(['terminal.access', 'containers.manage', 'secrets.mount.view']);
    serve([sealedMount]);
    const user = userEvent.setup();
    renderWithProviders(<TerminalTab containerId="c1" isRunning active />);

    await user.click(await screen.findByRole('button', { name: 'Open root shell' }));
    expect(connect).not.toHaveBeenCalled();
    await user.type(await screen.findByLabelText('Password'), 'hunter2');
    await user.click(within(await screen.findByRole('dialog')).getByRole('button', { name: 'Open root shell' }));

    await waitFor(() => expect(connect).toHaveBeenCalledTimes(1));
    expect(connect).toHaveBeenCalledWith({ root: true });

    connect.mockClear();
    await user.click(screen.getByRole('button', { name: /Connect/ }));
    expect(connect).toHaveBeenCalledTimes(1);
    expect(connect.mock.calls[0]?.[0]).toBeUndefined();
  });

  it('offers no root shell on a container without a sealed mount', async () => {
    grantPermissions(['terminal.access', 'containers.manage', 'secrets.mount.view']);
    serve([{ Type: 'volume', Name: 'pgdata', Destination: '/var/lib/postgresql' }]);
    renderWithProviders(<TerminalTab containerId="c1" isRunning active />);

    await screen.findByRole('button', { name: /Connect/ });
    expect(screen.queryByRole('button', { name: 'Open root shell' })).not.toBeInTheDocument();
  });
});
