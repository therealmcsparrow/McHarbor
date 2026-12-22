// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

import { within } from '@testing-library/react';
import { describeDestructiveDialog } from '../../../test/destructive';
import { DisableSealDialog, ResetCredentialsDialog, SealNowDialog } from './SealActionDialogs';

const NEW_PASSPHRASE = 'a brand new long passphrase';

describeDestructiveDialog({
  name: 'SealNowDialog',
  method: 'post',
  path: '*/api/seal/seal',
  permission: 'seal.manage',
  confirmLabel: 'Seal now',
  render: ({ onOpenChange, onSuccess }) => <SealNowDialog open onOpenChange={onOpenChange} onSuccess={onSuccess} />,
});

describeDestructiveDialog({
  name: 'DisableSealDialog',
  method: 'post',
  path: '*/api/seal/disable',
  permission: 'seal.manage',
  confirmLabel: 'Turn off the seal',
  body: { passphrase: 'the current seal passphrase', confirm: 'DISABLE' },
  fill: async (user, dialog) => {
    await user.type(within(dialog).getByLabelText('Current seal passphrase'), 'the current seal passphrase');
    await user.type(within(dialog).getByLabelText('Type DISABLE to confirm'), 'DISABLE');
  },
  render: ({ onOpenChange, onSuccess }) => <DisableSealDialog open onOpenChange={onOpenChange} onSuccess={onSuccess} />,
});

describeDestructiveDialog({
  name: 'ResetCredentialsDialog',
  method: 'post',
  path: '*/api/seal/credentials/reset',
  permission: 'seal.manage',
  confirmLabel: 'Reset credentials',
  body: { newPassphrase: NEW_PASSPHRASE, confirm: 'RESET' },
  fill: async (user, dialog) => {
    await user.type(within(dialog).getByLabelText('New passphrase'), NEW_PASSPHRASE);
    await user.type(within(dialog).getByLabelText('Repeat the new passphrase'), NEW_PASSPHRASE);
    await user.type(within(dialog).getByLabelText('Type RESET to confirm'), 'RESET');
  },
  render: ({ onOpenChange, onSuccess }) => (
    <ResetCredentialsDialog open onOpenChange={onOpenChange} onSuccess={onSuccess} />
  ),
});
