// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

import { SwitchWithoutBackupDialog } from './SwitchWithoutBackupDialog';
import { describeDestructiveDialog } from '../../../../test/destructive';

describeDestructiveDialog({
  name: 'SwitchWithoutBackupDialog',
  method: 'post',
  path: '*/api/encryption/switch',
  permission: 'encryption.rotate',
  confirmLabel: 'Switch without a backup',
  body: { withBackup: false },
  render: ({ onOpenChange, onSuccess }) => (
    <SwitchWithoutBackupDialog open onOpenChange={onOpenChange} onSuccess={onSuccess} />
  ),
});
