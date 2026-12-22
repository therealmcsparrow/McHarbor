// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

import { DeleteWorkloadPolicyDialog } from './DeleteWorkloadPolicyDialog';
import { describeDestructiveDialog } from '../../../test/destructive';

describeDestructiveDialog({
  name: 'DeleteWorkloadPolicyDialog',
  method: 'delete',
  path: '*/api/api-keys/workload-policies/p1',
  permission: 'api_keys.workload.manage',
  confirmLabel: 'Remove',
  render: ({ onOpenChange, onSuccess }) => (
    <DeleteWorkloadPolicyDialog policyId="p1" onOpenChange={onOpenChange} onSuccess={onSuccess} />
  ),
});
