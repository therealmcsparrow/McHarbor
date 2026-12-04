// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

import { lazy } from 'react';
import { IconApps, IconCommand } from '@tabler/icons-react';
import { PERM } from '@core/auth/permissionKeys';
import { SCROLL } from '@core/contracts/routes';
import { defineModule } from '@core/module/defineModule';

const StorePage = lazy(() => import('./pages/StorePage'));

export default defineModule({
  id: 'appstore',
  permissions: [
    PERM.DASHBOARD_WIDGETS_INSTALL,
    PERM.PLUGINS_DELETE,
    PERM.PLUGINS_MANAGE,
    PERM.PLUGINS_VIEW,
    PERM.SETTINGS_MANAGE,
    PERM.STORE_APPS_MANAGE,
    PERM.STORE_APPS_VIEW,
    PERM.STORE_NODES_MANAGE,
    PERM.STORE_NODES_VIEW,
    PERM.STORE_WIDGETS_MANAGE,
    PERM.STORE_WIDGETS_VIEW,
    PERM.UPDATES_MANAGE,
    PERM.UPDATES_VIEW,
  ],
  commands: [{ order: 180, to: '/store', labelKey: 'nav.store', icon: IconCommand }],
  routes: [{ path: 'store', page: StorePage, handle: SCROLL.data }],
  nav: [
    {
      section: 'deliver',
      order: 50,
      to: '/store',
      labelKey: 'nav.store',
      icon: IconApps,
      permission: PERM.STORE_APPS_VIEW,
    },
  ],
});
