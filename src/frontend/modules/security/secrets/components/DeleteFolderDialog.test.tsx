// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

import { DeleteFolderDialog } from './DeleteFolderDialog';
import { describeDestructiveDialog } from '../../../../test/destructive';

describeDestructiveDialog({
  name: 'DeleteFolderDialog',
  method: 'delete',
  path: '*/api/secrets/folders',
  permission: 'secrets.manage',
  confirmLabel: 'Delete folder',
  render: ({ onOpenChange, onSuccess }) => (
    <DeleteFolderDialog open path="team/db" onOpenChange={onOpenChange} onSuccess={onSuccess} />
  ),
});
