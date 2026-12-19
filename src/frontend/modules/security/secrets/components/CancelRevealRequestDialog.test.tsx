// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

import { CancelRevealRequestDialog } from './CancelRevealRequestDialog';
import { describeDestructiveDialog } from '../../../../test/destructive';

describeDestructiveDialog({
  name: 'CancelRevealRequestDialog',
  method: 'delete',
  path: '*/api/secrets/s1/reveal-requests/appr1',
  permission: 'secrets.reveal',
  confirmLabel: 'Cancel request',
  render: ({ onOpenChange, onSuccess }) => (
    <CancelRevealRequestDialog
      open
      onOpenChange={onOpenChange}
      onSuccess={onSuccess}
      secretId="s1"
      secretName="DB_ROOT"
      approvalId="appr1"
    />
  ),
});
