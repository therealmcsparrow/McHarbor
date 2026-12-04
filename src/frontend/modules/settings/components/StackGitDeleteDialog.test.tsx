// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

import { StackGitDeleteDialog } from './StackGitDeleteDialog';
import { describeDestructiveDialog } from '../../../test/destructive';

const plan = {
  id: 'p1',
  name: 'nightly',
  repoId: 'r1',
  branch: 'main',
  pathPrefix: '',
  cron: '0 3 * * *',
  enabled: true,
};

describeDestructiveDialog({
  name: 'StackGitDeleteDialog',
  method: 'delete',
  path: '*/api/gitops/stack-backups/p1',
  permission: 'backups.delete',
  confirmLabel: 'Delete',
  reportsSuccess: false,
  render: ({ onOpenChange }) => <StackGitDeleteDialog plan={plan} onOpenChange={onOpenChange} />,
});
