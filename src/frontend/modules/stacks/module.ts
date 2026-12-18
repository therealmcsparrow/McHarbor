// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

import { lazy } from 'react';
import { IconStack2 } from '@tabler/icons-react';
import { PERM } from '@core/auth/permissionKeys';
import { SCROLL } from '@core/contracts/routes';
import { defineModule } from '@core/module/defineModule';

const StacksPage = lazy(() => import('./pages/StacksPage'));
const StackDetailPage = lazy(() => import('./pages/StackDetailPage'));

export default defineModule({
  id: 'stacks',
  namespaces: ['stacks'],
  permissions: [
    PERM.GITOPS_APPROVE,
    PERM.GITOPS_MANAGE,
    PERM.GITOPS_VIEW,
    PERM.SECRETS_MANAGE,
    PERM.SECRETS_USE,
    PERM.STACKS_AUTOSCALE_MANAGE,
    PERM.STACKS_DELETE,
    PERM.STACKS_HOOKS_MANAGE,
    PERM.STACKS_MANAGE,
    PERM.STACKS_SLEEP_MANAGE,
    PERM.STACKS_VIEW,
    PERM.WORKFLOWS_RUN,
    PERM.WORKFLOWS_VIEW,
  ],
  commands: [{ order: 60, to: '/stacks', labelKey: 'nav.stacks', icon: IconStack2 }],
  routes: [
    { path: 'stacks', page: StacksPage, handle: SCROLL.data },
    { path: 'stacks/:name', page: StackDetailPage, handle: SCROLL.dataFlush },
  ],
  nav: [
    {
      section: 'docker',
      order: 20,
      to: '/stacks',
      labelKey: 'nav.stacks',
      icon: IconStack2,
      permission: PERM.STACKS_VIEW,
    },
  ],
});
