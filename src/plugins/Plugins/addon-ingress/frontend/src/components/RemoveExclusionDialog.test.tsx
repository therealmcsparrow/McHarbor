// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

import { beforeAll } from 'vitest';
import { i18n } from '../../../../../../frontend/test/i18n';
import { describeDestructiveDialog } from '../../../../../../frontend/test/destructive';
import ingressBundle from '../../../i18n/en/ingress.json';
import { RemoveExclusionDialog } from './RemoveExclusionDialog';
import type { WafExclusion } from '../types';

const exclusion: WafExclusion = {
  id: 'x1',
  routeId: 'r1',
  kind: 'target',
  ruleId: 942100,
  targetKind: 'args',
  targetName: 'q',
  note: '',
  createdBy: 'op',
  createdAt: '2026-12-19T10:00:00Z',
};

beforeAll(() => {
  i18n.addResourceBundle('en', 'ingress', ingressBundle, true, true);
  window.McharborHost = {
    ...window.McharborHost,
    environment: { snapshot: () => 'env-1', subscribe: () => () => undefined, list: () => [], subscribeList: () => () => undefined },
  };
});

describeDestructiveDialog({
  name: 'RemoveExclusionDialog',
  method: 'delete',
  path: '*/api/ingress/routes/r1/waf/exclusions/x1',
  permission: 'ingress.waf.manage',
  confirmLabel: 'Remove',
  render: ({ onOpenChange, onSuccess }) => (
    <RemoveExclusionDialog
      exclusion={exclusion}
      address="app.example.com"
      open
      onOpenChange={onOpenChange}
      onSuccess={onSuccess}
    />
  ),
});
