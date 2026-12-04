// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

import { DeleteBuildDialog } from './DeleteBuildDialog';
import { describeDestructiveDialog } from '../../../test/destructive';

describeDestructiveDialog({
  name: 'DeleteBuildDialog',
  method: 'delete',
  path: '*/api/builds/def-1',
  permission: 'builds.delete',
  confirmLabel: 'Delete',
  render: ({ onOpenChange, onSuccess }) => (
    <DeleteBuildDialog definition={{ id: 'def-1', name: 'web' }} onOpenChange={onOpenChange} onSuccess={onSuccess} />
  ),
});
