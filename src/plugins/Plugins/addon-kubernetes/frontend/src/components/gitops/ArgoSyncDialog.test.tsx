// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

import { beforeAll } from 'vitest';
import { i18n } from '../../../../../../../frontend/test/i18n';
import { describeDestructiveDialog } from '../../../../../../../frontend/test/destructive';
import gitopsBundle from '../../../../i18n/en/gitops.json';
import { ArgoSyncDialog } from './ArgoSyncDialog';
import type { ArgoSettings } from '../../gitops-types';

const noToken: ArgoSettings = { clusterId: 'c1', serverUrl: '', hasToken: false, hasCaCert: false, defaultSyncVia: 'kubernetes' };

beforeAll(() => {
  i18n.addResourceBundle('en', 'kubernetes', gitopsBundle, true, true);
});

// Sync with prune is the destructive variant: it deletes live resources Git no longer
// lists. The path choice and the prune gate are in test/plugins/k8s-gitops-sync.test.tsx,
// which can reach the host's msw and testing-library copies.
describeDestructiveDialog({
  name: 'ArgoSyncDialog (prune)',
  method: 'post',
  path: '*/api/kubernetes/gitops/argocd/applications/argocd/shop/sync',
  permission: 'kubernetes.gitops.manage',
  grant: ['kubernetes.gitops.manage', 'kubernetes.delete'],
  confirmLabel: 'Sync',
  body: { via: 'kubernetes', revision: '', prune: true },
  render: ({ onOpenChange, onSuccess }) => (
    <ArgoSyncDialog
      target={{ namespace: 'argocd', name: 'shop' }}
      settings={noToken}
      open
      initialPrune
      onOpenChange={onOpenChange}
      onSuccess={onSuccess}
    />
  ),
});
