// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

import { CancelDeployDialog } from './CancelDeployDialog';
import { describeDestructiveDialog } from '../../../test/destructive';

describeDestructiveDialog({
  name: 'CancelDeployDialog',
  method: 'post',
  path: '*/api/stacks/web/deploys/dep1/cancel',
  permission: 'stacks.manage',
  confirmLabel: 'Cancel deploy',
  render: ({ onOpenChange, onSuccess }) => (
    <CancelDeployDialog open stackName="web" deployId="dep1" onOpenChange={onOpenChange} onSuccess={onSuccess} />
  ),
});
