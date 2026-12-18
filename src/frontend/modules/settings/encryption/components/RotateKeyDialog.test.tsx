// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

import { RotateKeyDialog } from './RotateKeyDialog';
import { describeDestructiveDialog } from '../../../../test/destructive';

describeDestructiveDialog({
  name: 'RotateKeyDialog',
  method: 'post',
  path: '*/api/encryption/rotate',
  permission: 'encryption.rotate',
  confirmLabel: 'Rotate key',
  render: ({ onOpenChange, onSuccess }) => <RotateKeyDialog open onOpenChange={onOpenChange} onSuccess={onSuccess} />,
});
