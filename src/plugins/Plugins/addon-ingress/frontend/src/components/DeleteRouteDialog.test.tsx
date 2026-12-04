// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

import { beforeAll } from 'vitest';
import { i18n } from '../../../../../../frontend/test/i18n';
import { describeDestructiveDialog } from '../../../../../../frontend/test/destructive';
import ingressBundle from '../../../i18n/en/ingress.json';
import { DeleteRouteDialog } from './DeleteRouteDialog';
import type { IngressRoute } from '../types';

const route: IngressRoute = {
  id: 'r1',
  environmentId: 'env-1',
  host: 'app.example.com',
  pathPrefix: '',
  stripPrefix: false,
  target: 'web',
  port: 8080,
  redirectHttps: true,
  authUser: '',
  hasAuth: false,
  allowIps: [],
  lastError: '',
};

beforeAll(() => {
  i18n.addResourceBundle('en', 'ingress', ingressBundle, true, true);
  window.McharborHost = {
    ...window.McharborHost,
    environment: { snapshot: () => 'env-1', subscribe: () => () => undefined, list: () => [], subscribeList: () => () => undefined },
  };
});

describeDestructiveDialog({
  name: 'DeleteRouteDialog',
  method: 'delete',
  path: '*/api/ingress/routes/r1',
  permission: 'ingress.delete',
  confirmLabel: 'Delete',
  render: ({ onOpenChange, onSuccess }) => (
    <DeleteRouteDialog route={route} open onOpenChange={onOpenChange} onSuccess={onSuccess} />
  ),
});
