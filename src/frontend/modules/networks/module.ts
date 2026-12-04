// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

import { lazy } from 'react';
import { IconNetwork } from '@tabler/icons-react';
import { PERM } from '@core/auth/permissionKeys';
import { SCROLL } from '@core/contracts/routes';
import { defineModule } from '@core/module/defineModule';

const NetworksPage = lazy(() => import('./pages/NetworksPage'));
const NetworkDetailPage = lazy(() => import('./pages/NetworkDetailPage'));

export default defineModule({
  id: 'networks',
  namespaces: ['networks'],
  permissions: [PERM.NETWORKS_DELETE, PERM.NETWORKS_MANAGE, PERM.NETWORKS_VIEW],
  commands: [{ order: 50, to: '/networks', labelKey: 'nav.networks', icon: IconNetwork }],
  routes: [
    { path: 'networks', page: NetworksPage, handle: SCROLL.data },
    { path: 'networks/:id', page: NetworkDetailPage, handle: SCROLL.pageFlush },
  ],
  nav: [
    {
      section: 'docker',
      order: 50,
      to: '/networks',
      labelKey: 'nav.networks',
      icon: IconNetwork,
      permission: PERM.NETWORKS_VIEW,
    },
  ],
});
