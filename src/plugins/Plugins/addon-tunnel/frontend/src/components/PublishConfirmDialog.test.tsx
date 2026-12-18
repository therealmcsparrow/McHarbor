// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

import { screen, waitFor, within } from '../../../../../../frontend/node_modules/@testing-library/react';
import userEvent from '../../../../../../frontend/node_modules/@testing-library/user-event';
import { http, HttpResponse } from '../../../../../../frontend/node_modules/msw';
import { beforeAll, describe, expect, it, vi } from 'vitest';
import { i18n } from '../../../../../../frontend/test/i18n';
import { describeDestructiveDialog } from '../../../../../../frontend/test/destructive';
import { grantPermissions } from '../../../../../../frontend/test/permissions';
import { renderWithProviders } from '../../../../../../frontend/test/render';
import { server } from '../../../../../../frontend/test/server';
import tunnelBundle from '../../../i18n/en/tunnel.json';
import { PublishConfirmDialog } from './PublishConfirmDialog';
import type { ExposureInput, Tunnel } from '../types';

const tunnel: Tunnel = {
  id: 't1',
  environmentId: 'env-1',
  name: 'edge',
  provider: 'cloudflare',
  placement: 'environment',
  stack: '',
  network: '',
  tokenSecret: 'cf-connector',
  apiTokenSecret: 'cf-api',
  accountId: '',
  tunnelId: '',
  zoneId: '',
  zoneName: 'example.com',
  nodeName: '',
  tailnetDomain: '',
  container: 'mcharbor-tunnel-abc',
  lastError: '',
  state: 'running',
  exposures: 0,
};

const draft: ExposureInput = {
  hostname: 'app.example.com',
  target: 'web',
  port: 8080,
  listenPort: 0,
  funnel: false,
  confirmFunnel: false,
};

beforeAll(() => {
  i18n.addResourceBundle('en', 'tunnel', tunnelBundle, true, true);
  window.McharborHost = {
    ...window.McharborHost,
    environment: { snapshot: () => 'env-1', subscribe: () => () => undefined, list: () => [], subscribeList: () => () => undefined },
  };
});

describeDestructiveDialog({
  name: 'PublishConfirmDialog',
  method: 'post',
  path: '*/api/tunnel/tunnels/t1/exposures',
  permission: 'tunnel.manage',
  confirmLabel: 'Publish',
  body: { ...draft, confirmFunnel: false },
  render: ({ onOpenChange, onSuccess }) => (
    <PublishConfirmDialog tunnel={tunnel} draft={draft} open onOpenChange={onOpenChange} onSuccess={onSuccess} />
  ),
});

describe('PublishConfirmDialog for a Tailscale Funnel exposure', () => {
  const funnelTunnel: Tunnel = { ...tunnel, provider: 'tailscale', nodeName: 'shop', tailnetDomain: 'tail1.ts.net' };
  const funnelDraft: ExposureInput = { ...draft, hostname: 'shop.tail1.ts.net', funnel: true };

  it('states that the whole internet can reach it and sends nothing until that is acknowledged', async () => {
    const calls = vi.fn();
    server.use(
      http.post('*/api/tunnel/tunnels/t1/exposures', async ({ request }) => {
        calls(await request.json());
        return HttpResponse.json({ success: true, data: {} });
      }),
    );
    grantPermissions(['tunnel.manage']);
    const user = userEvent.setup();
    renderWithProviders(<PublishConfirmDialog tunnel={funnelTunnel} draft={funnelDraft} open onOpenChange={() => undefined} />);

    const dialog = await screen.findByRole('dialog');
    expect(within(dialog).getAllByText(/whole internet/i)).toHaveLength(2);
    const confirm = within(dialog).getByRole('button', { name: 'Publish' });
    expect(confirm).toBeDisabled();
    await user.click(confirm);
    expect(calls).not.toHaveBeenCalled();

    await user.click(within(dialog).getByRole('switch'));
    expect(confirm).toBeEnabled();
    await user.click(confirm);
    await waitFor(() => expect(calls).toHaveBeenCalledTimes(1));
    expect(calls).toHaveBeenCalledWith(expect.objectContaining({ funnel: true, confirmFunnel: true }));
  });
});
