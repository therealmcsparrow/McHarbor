// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

import { UnlinkReferenceDialog } from './UnlinkReferenceDialog';
import { describeDestructiveDialog } from '../../../../test/destructive';

describeDestructiveDialog({
  name: 'UnlinkReferenceDialog',
  method: 'delete',
  path: '*/api/secrets/s1/references/ref1',
  permission: 'secrets.manage',
  confirmLabel: 'Unlink',
  reportsSuccess: false,
  render: ({ onOpenChange }) => (
    <UnlinkReferenceDialog
      open
      onOpenChange={onOpenChange}
      secretId="s1"
      reference={{
        id: 'ref1',
        secretId: 's1',
        resourceType: 'link:registries',
        resourceId: 'reg1',
        resourceName: 'ghcr',
        field: 'password',
        appliedVersion: 1,
        createdAt: '2026-12-01T00:00:00Z',
      }}
      rowName="ghcr"
      store="Registry"
    />
  ),
});
