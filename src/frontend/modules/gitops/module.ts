// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

import { lazy } from 'react';
import { IconRocket } from '@tabler/icons-react';
import { PERM } from '@core/auth/permissionKeys';
import { SCROLL } from '@core/contracts/routes';
import { defineModule } from '@core/module/defineModule';

const GitOpsPage = lazy(() => import('./pages/GitOpsPage').then((m) => ({ default: m.GitOpsPage })));

export default defineModule({
  id: 'gitops',
  namespaces: ['gitops'],
  permissions: [PERM.GITOPS_APPROVE, PERM.GITOPS_DELETE, PERM.GITOPS_MANAGE, PERM.GITOPS_VIEW],
  commands: [{ order: 160, to: '/gitops', labelKey: 'nav.gitops', icon: IconRocket }],
  routes: [{ path: 'gitops', page: GitOpsPage, handle: SCROLL.data }],
  nav: [
    {
      section: 'deliver',
      order: 30,
      to: '/gitops',
      labelKey: 'nav.gitops',
      icon: IconRocket,
      permission: PERM.GITOPS_VIEW,
    },
  ],
});
