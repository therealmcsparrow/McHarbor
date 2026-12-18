// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

import { beforeAll } from 'vitest';
import { i18n } from '../../../../../../frontend/test/i18n';
import { describeDestructiveDialog } from '../../../../../../frontend/test/destructive';
import ingressBundle from '../../../i18n/en/ingress.json';
import { WafModeDialog } from './WafModeDialog';
import type { WafRouteState } from '../types';

const route: WafRouteState = { routeId: 'r1', host: 'app.example.com', pathPrefix: '', mode: 'block', exclusions: [] };

beforeAll(() => {
  i18n.addResourceBundle('en', 'ingress', ingressBundle, true, true);
  window.McharborHost = {
    ...window.McharborHost,
    environment: { snapshot: () => 'env-1', subscribe: () => () => undefined, list: () => [], subscribeList: () => () => undefined },
  };
});

// Lowering a route's mode lets through requests the rule set would stop.
describeDestructiveDialog({
  name: 'WafModeDialog (mode down)',
  method: 'put',
  path: '*/api/ingress/routes/r1/waf',
  permission: 'ingress.waf.manage',
  confirmLabel: 'Lower protection',
  body: { mode: 'off', confirm: false },
  render: ({ onOpenChange, onSuccess }) => (
    <WafModeDialog route={route} mode="off" kind="down" open onOpenChange={onOpenChange} onSuccess={onSuccess} />
  ),
});

// The first enable recreates the proxy container, so it carries the confirmation the server requires.
describeDestructiveDialog({
  name: 'WafModeDialog (first enable)',
  method: 'put',
  path: '*/api/ingress/routes/r1/waf',
  permission: 'ingress.waf.manage',
  grant: ['ingress.waf.manage', 'ingress.manage'],
  confirmLabel: 'Enable firewall',
  body: { mode: 'detect', confirm: true },
  render: ({ onOpenChange, onSuccess }) => (
    <WafModeDialog
      route={{ ...route, mode: 'off' }}
      mode="detect"
      kind="switch"
      open
      onOpenChange={onOpenChange}
      onSuccess={onSuccess}
    />
  ),
});
