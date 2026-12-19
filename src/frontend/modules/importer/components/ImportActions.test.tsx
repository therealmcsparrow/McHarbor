// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

import { DeployDialog, DiscardDialog } from './ImportActions';
import { describeDestructiveDialog } from '../../../test/destructive';

describeDestructiveDialog({
  name: 'DiscardDialog',
  method: 'delete',
  path: '*/api/imports/s1',
  permission: 'imports.manage',
  confirmLabel: 'Discard import',
  render: ({ onOpenChange, onSuccess }) => (
    <DiscardDialog sessionId="s1" isOpen onOpenChange={onOpenChange} onSuccess={onSuccess} />
  ),
});

describeDestructiveDialog({
  name: 'DeployDialog (bulk deploy of imported stacks)',
  method: 'post',
  path: '*/api/stacks/web/up',
  permission: 'stacks.manage',
  confirmLabel: 'Deploy',
  render: ({ onOpenChange, onSuccess }) => (
    <DeployDialog
      stacks={[{ name: 'web', envId: 'env1' }]}
      title="Deploy 1 imported stacks?"
      description="Runs compose up."
      isOpen
      onOpenChange={onOpenChange}
      onSuccess={onSuccess}
    />
  ),
});
