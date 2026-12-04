// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

import { StackGitRestoreDialog } from './StackGitRestoreDialog';
import { describeDestructiveDialog } from '../../../test/destructive';

const request = { planId: 'p1', commit: 'abcdef0123456789', prune: true, fingerprint: 'fp-1' };
const summary = {
  create: 1,
  change: 2,
  delete: 1,
  unmanaged: 0,
  invalid: 0,
  readonly: 0,
  unchanged: 3,
  denied: 0,
};

describeDestructiveDialog({
  name: 'StackGitRestoreDialog',
  method: 'post',
  path: '*/api/gitops/stack-backups/p1/restore/apply',
  permission: 'restore.run',
  confirmLabel: 'Restore',
  body: { commit: request.commit, prune: true, fingerprint: 'fp-1' },
  render: ({ onOpenChange, onSuccess }) => (
    <StackGitRestoreDialog request={request} summary={summary} onOpenChange={onOpenChange} onSuccess={onSuccess} />
  ),
});
