// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

import { lazy } from 'react';
import { IconActivity } from '@tabler/icons-react';
import { PERM } from '@core/auth/permissionKeys';
import { SCROLL } from '@core/contracts/routes';
import { defineModule } from '@core/module/defineModule';

const ActivityPage = lazy(() => import('./pages/ActivityPage'));

export default defineModule({
  id: 'activity',
  permissions: [PERM.ACTIVITY_VIEW],
  commands: [{ order: 100, to: '/activity', labelKey: 'nav.activity', icon: IconActivity }],
  routes: [{ path: 'activity', page: ActivityPage, handle: SCROLL.data }],
  nav: [
    {
      section: 'operate',
      order: 30,
      to: '/activity',
      labelKey: 'nav.activity',
      icon: IconActivity,
      permission: PERM.ACTIVITY_VIEW,
    },
  ],
});
