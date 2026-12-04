// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

import { ConfigApplyDialog } from './ConfigApplyDialog';
import { describeDestructiveDialog } from '../../../test/destructive';

const request = { format: 'yaml' as const, content: 'apiVersion: mcharbor.io/v1\n', prune: true, fingerprint: 'fp-1' };
const summary = { create: 1, change: 2, delete: 1, unmanaged: 0, invalid: 0, readonly: 0, unchanged: 3, denied: 0 };

describeDestructiveDialog({
  name: 'ConfigApplyDialog',
  method: 'post',
  path: '*/api/config-sync/apply',
  permission: 'config_sync.manage',
  confirmLabel: 'Apply',
  body: request,
  render: ({ onOpenChange, onSuccess }) => (
    <ConfigApplyDialog request={request} summary={summary} onOpenChange={onOpenChange} onSuccess={onSuccess} />
  ),
});
