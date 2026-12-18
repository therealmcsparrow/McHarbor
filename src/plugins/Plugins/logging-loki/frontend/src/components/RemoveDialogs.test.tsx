// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

import { beforeAll } from 'vitest';
import { i18n } from '../../../../../../frontend/test/i18n';
import { describeDestructiveDialog } from '../../../../../../frontend/test/destructive';
import lokiBundle from '../../../i18n/en/loki.json';
import { RemoveShipperDialog } from './RemoveShipperDialog';
import { RemoveStoreDialog } from './RemoveStoreDialog';
import type { ShipperRow } from '../types';

const row: ShipperRow = {
  environmentId: 'env-2',
  environmentName: 'Edge',
  shipper: { environmentId: 'env-2', kind: 'docker', status: 'running', updatedAt: '2026-12-18T10:00:00Z' },
  retentionDays: 30,
  ingestRateMb: 4,
  retentionLocked: false,
};

beforeAll(() => {
  i18n.addResourceBundle('en', 'loki', lokiBundle, true, true);
  window.McharborHost = {
    ...window.McharborHost,
    environment: { snapshot: () => 'env-1', subscribe: () => () => undefined, list: () => [], subscribeList: () => () => undefined },
  };
});

// The store is removed from the environment it runs on, never the selected one.
describeDestructiveDialog({
  name: 'RemoveStoreDialog',
  method: 'delete',
  path: '*/api/loki/store',
  permission: 'loki.delete',
  confirmLabel: 'Remove store',
  render: ({ onOpenChange, onSuccess }) => (
    <RemoveStoreDialog environmentId="env-store" open onOpenChange={onOpenChange} onSuccess={onSuccess} />
  ),
});

// A shipper is removed for its own row's environment, in the path and in ?env= alike.
describeDestructiveDialog({
  name: 'RemoveShipperDialog',
  method: 'delete',
  path: '*/api/loki/shippers/env-2',
  permission: 'loki.delete',
  confirmLabel: 'Remove shipper',
  render: ({ onOpenChange, onSuccess }) => (
    <RemoveShipperDialog row={row} open onOpenChange={onOpenChange} onSuccess={onSuccess} />
  ),
});
