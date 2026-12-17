// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

import { DeleteCleanupScheduleDialog } from './DeleteCleanupScheduleDialog';
import { describeDestructiveDialog } from '../../../test/destructive';

describeDestructiveDialog({
  name: 'DeleteCleanupScheduleDialog',
  method: 'delete',
  path: '*/api/images/cleanup-schedule',
  permission: 'images.manage',
  confirmLabel: 'Delete schedule',
  render: ({ onOpenChange, onSuccess }) => (
    <DeleteCleanupScheduleDialog open onOpenChange={onOpenChange} onSuccess={onSuccess} />
  ),
});
