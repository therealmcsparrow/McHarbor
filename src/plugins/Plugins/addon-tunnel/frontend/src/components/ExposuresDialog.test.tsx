// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

import { screen, within } from '../../../../../../frontend/node_modules/@testing-library/react';
import { http, HttpResponse } from '../../../../../../frontend/node_modules/msw';
import { beforeAll, describe, expect, it } from 'vitest';
import { i18n } from '../../../../../../frontend/test/i18n';
import { grantPermissions } from '../../../../../../frontend/test/permissions';
import { renderWithProviders } from '../../../../../../frontend/test/render';
import { server } from '../../../../../../frontend/test/server';
import tunnelBundle from '../../../i18n/en/tunnel.json';
import { ExposuresDialog } from './ExposuresDialog';
import type { Exposure, Tunnel } from '../types';

const tunnel: Tunnel = {
  id: 't1',
  environmentId: 'env-1',
  name: 'edge',
  provider: 'cloudflare',
  placement: 'stack',
  stack: 'shop',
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
  exposures: 2,
};

const exposure = (hostname: string, suspended: boolean): Exposure => ({
  id: hostname,
  tunnelId: 't1',
  hostname,
  target: 'web',
  port: 80,
  listenPort: 0,
  funnel: false,
  managedBy: '',
  lastError: '',
  container: 'shop-web-1',
  suspended,
  suspendedAt: suspended ? '2026-12-18T10:00:00Z' : '',
});

beforeAll(() => {
  i18n.addResourceBundle('en', 'tunnel', tunnelBundle, true, true);
  window.McharborHost = {
    ...window.McharborHost,
    environment: { snapshot: () => 'env-1', subscribe: () => () => undefined, list: () => [], subscribeList: () => () => undefined },
  };
});

describe('ExposuresDialog', () => {
  it('marks an exposure whose target container is gone as Target missing, and only that one', async () => {
    server.use(
      http.get('*/api/tunnel/tunnels/t1/exposures', () =>
        HttpResponse.json({ success: true, data: [exposure('down.example.com', true), exposure('up.example.com', false)] }),
      ),
    );
    grantPermissions(['tunnel.view', 'tunnel.delete']);
    renderWithProviders(<ExposuresDialog tunnel={tunnel} open onOpenChange={() => undefined} />);

    const down = (await screen.findByText('down.example.com')).closest('li') as HTMLElement;
    const up = screen.getByText('up.example.com').closest('li') as HTMLElement;
    expect(within(down).getByText('Target missing')).toBeInTheDocument();
    expect(within(up).queryByText('Target missing')).not.toBeInTheDocument();
  });
});
