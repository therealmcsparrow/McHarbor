// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

import { ConfigGitApplyDialog } from './ConfigGitApplyDialog';
import { describeDestructiveDialog } from '../../../test/destructive';

const request = { commit: 'abc1234def5678', fingerprint: 'fp-git' };
const summary = {
  create: 1,
  change: 0,
  delete: 1,
  unmanaged: 0,
  invalid: 0,
  readonly: 0,
  unchanged: 0,
  denied: 0,
  widening: 1,
};

describeDestructiveDialog({
  name: 'ConfigGitApplyDialog',
  method: 'post',
  path: '*/api/config-sync/git-source/apply',
  permission: 'config_sync.manage',
  confirmLabel: 'Apply',
  // The dialog names the widening steps, so confirming it is what accepts them.
  body: { ...request, acceptWidening: true },
  render: ({ onOpenChange, onSuccess }) => (
    <ConfigGitApplyDialog request={request} summary={summary} onOpenChange={onOpenChange} onSuccess={onSuccess} />
  ),
});
