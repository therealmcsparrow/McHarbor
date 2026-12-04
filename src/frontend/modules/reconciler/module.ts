// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

import { lazy } from 'react';
import { IconRefresh } from '@tabler/icons-react';
import { PERM } from '@core/auth/permissionKeys';
import { SCROLL } from '@core/contracts/routes';
import { defineModule } from '@core/module/defineModule';

const ReconcilerPage = lazy(() => import('./pages/ReconcilerPage'));
const DriftReportPage = lazy(() => import('./pages/DriftReportPage'));
const ProposalsPage = lazy(() => import('./pages/ProposalsPage'));
const SourcesPage = lazy(() => import('./pages/SourcesPage'));

export default defineModule({
  id: 'reconciler',
  namespaces: ['reconciler'],
  permissions: [PERM.RECONCILER_ENFORCE, PERM.RECONCILER_MANAGE, PERM.RECONCILER_VIEW],
  commands: [{ order: 120, to: '/reconciler', labelKey: 'nav.reconciler', icon: IconRefresh }],
  routes: [
    { path: 'reconciler', page: ReconcilerPage, handle: SCROLL.data },
    { path: 'reconciler/report', page: DriftReportPage, handle: SCROLL.data },
    { path: 'reconciler/proposals', page: ProposalsPage, handle: SCROLL.data },
    { path: 'reconciler/sources', page: SourcesPage, handle: SCROLL.data },
  ],
  nav: [
    {
      section: 'operate',
      order: 60,
      to: '/reconciler',
      labelKey: 'nav.reconciler',
      icon: IconRefresh,
      permission: PERM.RECONCILER_VIEW,
    },
  ],
});
