// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

import { lazy } from 'react';
import { IconHistory, IconFileText } from '@tabler/icons-react';
import { PERM } from '@core/auth/permissionKeys';
import { SCROLL } from '@core/contracts/routes';
import { defineModule } from '@core/module/defineModule';

const LifecycleLogPage = lazy(() => import('./pages/LifecycleLogPage'));

export default defineModule({
  id: 'lifecycle',
  permissions: [PERM.EVENTS_VIEW],
  commands: [{ order: 90, to: '/lifecycle', labelKey: 'nav.logging', icon: IconFileText }],
  routes: [{ path: 'lifecycle', page: LifecycleLogPage, handle: SCROLL.data }],
  nav: [
    {
      section: 'operate',
      order: 40,
      to: '/lifecycle',
      labelKey: 'nav.logging',
      icon: IconHistory,
      permission: PERM.EVENTS_VIEW,
    },
  ],
});
