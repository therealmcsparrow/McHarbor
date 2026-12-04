// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

import { MergePullRequestDialog } from './MergePullRequestDialog';
import { describeDestructiveDialog } from '../../../../test/destructive';

describeDestructiveDialog({
  name: 'MergePullRequestDialog',
  method: 'post',
  path: '*/api/gitops/stacks/web/pull-request/merge',
  permission: 'gitops.approve',
  confirmLabel: 'Merge pull request',
  render: ({ onOpenChange, onSuccess }) => (
    <MergePullRequestDialog stackName="web" open onOpenChange={onOpenChange} onSuccess={onSuccess} />
  ),
});
