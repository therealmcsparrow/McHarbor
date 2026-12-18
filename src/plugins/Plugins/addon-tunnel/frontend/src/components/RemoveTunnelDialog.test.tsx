// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

import { beforeAll } from 'vitest';
import { i18n } from '../../../../../../frontend/test/i18n';
import { describeDestructiveDialog } from '../../../../../../frontend/test/destructive';
import tunnelBundle from '../../../i18n/en/tunnel.json';
import { RemoveTunnelDialog } from './RemoveTunnelDialog';
import type { Tunnel } from '../types';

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
  exposures: 2,
};

beforeAll(() => {
  i18n.addResourceBundle('en', 'tunnel', tunnelBundle, true, true);
  window.McharborHost = {
    ...window.McharborHost,
    environment: { snapshot: () => 'env-1', subscribe: () => () => undefined, list: () => [], subscribeList: () => () => undefined },
  };
});

describeDestructiveDialog({
  name: 'RemoveTunnelDialog',
  method: 'delete',
  path: '*/api/tunnel/tunnels/t1',
  permission: 'tunnel.delete',
  confirmLabel: 'Remove',
  render: ({ onOpenChange, onSuccess }) => (
    <RemoveTunnelDialog tunnel={tunnel} open onOpenChange={onOpenChange} onSuccess={onSuccess} />
  ),
});
