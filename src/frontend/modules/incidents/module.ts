// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

import { lazy } from 'react';
import { IconFlame } from '@tabler/icons-react';
import { PERM } from '@core/auth/permissionKeys';
import { SCROLL } from '@core/contracts/routes';
import { defineModule } from '@core/module/defineModule';

const IncidentsPage = lazy(() => import('./pages/IncidentsPage'));
const FindingsPage = lazy(() => import('./pages/FindingsPage'));
const IncidentDetailPage = lazy(() => import('./pages/IncidentDetailPage'));

export default defineModule({
  id: 'incidents',
  namespaces: ['incidents'],
  permissions: [PERM.INCIDENTS_MANAGE, PERM.INCIDENTS_VIEW],
  routes: [
    { path: 'incidents', page: IncidentsPage, handle: SCROLL.data },
    { path: 'incidents/findings', page: FindingsPage, handle: SCROLL.data },
    { path: 'incidents/:id', page: IncidentDetailPage },
  ],
  nav: [
    {
      section: 'operate',
      order: 70,
      to: '/incidents',
      labelKey: 'nav.incidents',
      icon: IconFlame,
      permission: PERM.INCIDENTS_VIEW,
    },
  ],
});
