// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

import { UnlinkGitSourceDialog } from './UnlinkGitSourceDialog';
import { describeDestructiveDialog } from '../../../../test/destructive';

describeDestructiveDialog({
  name: 'UnlinkGitSourceDialog',
  method: 'delete',
  path: '*/api/gitops/stacks/web/source',
  permission: 'gitops.manage',
  confirmLabel: 'Unlink',
  render: ({ onOpenChange, onSuccess }) => (
    <UnlinkGitSourceDialog stackName="web" open onOpenChange={onOpenChange} onSuccess={onSuccess} />
  ),
});
