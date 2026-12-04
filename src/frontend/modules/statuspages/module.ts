// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

import { lazy } from 'react';
import { IconActivityHeartbeat } from '@tabler/icons-react';
import { PERM } from '@core/auth/permissionKeys';
import { SCROLL } from '@core/contracts/routes';
import { defineModule } from '@core/module/defineModule';

const StatusPagesPage = lazy(() => import('./pages/StatusPagesPage'));
const PublicStatusPage = lazy(() => import('./pages/PublicStatusPage'));

export default defineModule({
  id: 'statuspages',
  namespaces: ['statuspages'],
  permissions: [PERM.STATUS_PAGES_MANAGE, PERM.STATUS_PAGES_VIEW],
  routes: [
    { path: 'status-pages', page: StatusPagesPage, handle: SCROLL.data },
    { path: '/status/:slug', page: PublicStatusPage, mount: 'root' },
  ],
  nav: [
    {
      section: 'operate',
      order: 90,
      to: '/status-pages',
      labelKey: 'nav.statusPages',
      icon: IconActivityHeartbeat,
      permission: PERM.STATUS_PAGES_VIEW,
    },
  ],
});
