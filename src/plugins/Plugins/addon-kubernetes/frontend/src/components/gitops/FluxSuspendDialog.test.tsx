// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

import { beforeAll } from 'vitest';
import { i18n } from '../../../../../../../frontend/test/i18n';
import { describeDestructiveDialog } from '../../../../../../../frontend/test/destructive';
import gitopsBundle from '../../../../i18n/en/gitops.json';
import { FluxSuspendDialog } from './FluxSuspendDialog';

beforeAll(() => {
  i18n.addResourceBundle('en', 'kubernetes', gitopsBundle, true, true);
});

describeDestructiveDialog({
  name: 'FluxSuspendDialog',
  method: 'post',
  path: '*/api/kubernetes/gitops/flux/kustomizations/flux-system/apps/suspend',
  permission: 'kubernetes.gitops.manage',
  confirmLabel: 'Suspend',
  render: ({ onOpenChange, onSuccess }) => (
    <FluxSuspendDialog
      target={{ kind: 'kustomizations', namespace: 'flux-system', name: 'apps' }}
      open
      onOpenChange={onOpenChange}
      onSuccess={onSuccess}
    />
  ),
});
