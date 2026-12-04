// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

import { ConfigGitRemoveDialog } from './ConfigGitRemoveDialog';
import { describeDestructiveDialog } from '../../../test/destructive';

describeDestructiveDialog({
  name: 'ConfigGitRemoveDialog',
  method: 'delete',
  path: '*/api/config-sync/git-source',
  permission: 'config_sync.manage',
  confirmLabel: 'Remove source',
  render: ({ onOpenChange, onSuccess }) => (
    <ConfigGitRemoveDialog open onOpenChange={onOpenChange} onSuccess={onSuccess} />
  ),
});
