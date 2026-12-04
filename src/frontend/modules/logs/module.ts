// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

import { lazy } from 'react';
import { IconFileText } from '@tabler/icons-react';
import { PERM } from '@core/auth/permissionKeys';
import { SCROLL } from '@core/contracts/routes';
import { defineModule } from '@core/module/defineModule';

const LogsPage = lazy(() => import('./pages/LogsPage'));

export default defineModule({
  id: 'logs',
  permissions: [PERM.LOGS_VIEW],
  commands: [{ order: 80, to: '/logs', labelKey: 'nav.logs', icon: IconFileText }],
  routes: [{ path: 'logs', page: LogsPage, handle: SCROLL.data }],
  nav: [
    {
      section: 'operate',
      order: 10,
      to: '/logs',
      labelKey: 'nav.logs',
      icon: IconFileText,
      permission: PERM.LOGS_VIEW,
    },
  ],
});
