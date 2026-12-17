// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

import { DeleteScanDigestDialog } from './DeleteScanDigestDialog';
import { describeDestructiveDialog } from '../../../test/destructive';

describeDestructiveDialog({
  name: 'DeleteScanDigestDialog',
  method: 'delete',
  path: '*/api/scans/digests/d1',
  permission: 'scans.digests.manage',
  confirmLabel: 'Delete digest',
  render: ({ onOpenChange, onSuccess }) => (
    <DeleteScanDigestDialog digest={{ id: 'd1', name: 'Weekly' }} onOpenChange={onOpenChange} onSuccess={onSuccess} />
  ),
});
