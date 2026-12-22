// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

import { StopOnBehalfDialog } from './StopOnBehalfDialog';
import { describeDestructiveDialog } from '../../../test/destructive';

describeDestructiveDialog({
  name: 'StopOnBehalfDialog',
  method: 'delete',
  path: '*/api/users/svc-1/api-keys/on-behalf',
  permission: 'users.manage',
  confirmLabel: 'Remove',
  render: ({ onOpenChange, onSuccess }) => (
    <StopOnBehalfDialog userId="svc-1" open onOpenChange={onOpenChange} onSuccess={onSuccess} />
  ),
});
