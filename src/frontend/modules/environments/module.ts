// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

import { lazy } from 'react';
import { IconWorld } from '@tabler/icons-react';
import { PERM } from '@core/auth/permissionKeys';
import { SCROLL } from '@core/contracts/routes';
import { defineModule } from '@core/module/defineModule';

const EnvironmentsPage = lazy(() => import('./pages/EnvironmentsPage'));
const EnvironmentDetailPage = lazy(() => import('./pages/EnvironmentDetailPage'));

export default defineModule({
  id: 'environments',
  namespaces: ['environments'],
  permissions: [
    PERM.DATA_ROOT_MOVE,
    PERM.ENVIRONMENTS_MANAGE,
    PERM.ENVIRONMENTS_VIEW,
    PERM.HOST_MANAGE,
    PERM.HOST_VIEW,
    PERM.TERMINAL_ACCESS,
  ],
  commands: [{ order: 140, to: '/environments', labelKey: 'nav.environments', icon: IconWorld }],
  routes: [
    { path: 'environments', page: EnvironmentsPage, handle: SCROLL.data },
    { path: 'environments/:id', page: EnvironmentDetailPage, handle: SCROLL.pageFlush },
  ],
  nav: [
    {
      section: 'deliver',
      order: 10,
      to: '/environments',
      labelKey: 'nav.environments',
      icon: IconWorld,
      permission: PERM.ENVIRONMENTS_VIEW,
    },
  ],
});
