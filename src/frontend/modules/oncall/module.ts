// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

import { lazy } from 'react';
import { PERM } from '@core/auth/permissionKeys';
import { defineModule } from '@core/module/defineModule';
// The PWA shell is a layout, not a page: it was imported eagerly by the router before, and still is.
import { OnCallLayout } from './layout/OnCallLayout';

const AlertsPage = lazy(() => import('./pages/AlertsPage'));
const FleetPage = lazy(() => import('./pages/FleetPage'));
const ContainerPage = lazy(() => import('./pages/ContainerPage'));
const LogsPage = lazy(() => import('./pages/LogsPage'));
const RunbookPage = lazy(() => import('./pages/RunbookPage'));
const ApprovalsPage = lazy(() => import('./pages/ApprovalsPage'));
const DevicePage = lazy(() => import('./pages/DevicePage'));
const InstallPage = lazy(() => import('./pages/InstallPage'));
const InstancesPage = lazy(() => import('./pages/InstancesPage'));

export default defineModule({
  id: 'oncall',
  namespaces: ['oncall'],
  permissions: [
    PERM.ALERTS_VIEW,
    PERM.CONTAINERS_MANAGE,
    PERM.IN_APP_NOTIFICATIONS_VIEW,
    PERM.LOGS_VIEW,
    PERM.RUNBOOKS_RUN,
    PERM.RUNBOOKS_VIEW,
    PERM.USERS_MANAGE,
  ],
  routes: [
    {
      mount: 'root',
      path: '/oncall',
      layout: OnCallLayout,
      guard: 'mfa',
      children: [
        { index: true, redirect: '/oncall/alerts' },
        { path: 'alerts', page: AlertsPage },
        { path: 'fleet', page: FleetPage },
        { path: 'containers/:envId/:containerId', page: ContainerPage },
        { path: 'containers/:envId/:containerId/logs', page: LogsPage },
        { path: 'runbooks/:runbookId', page: RunbookPage },
        { path: 'approvals', page: ApprovalsPage },
        { path: 'device', page: DevicePage },
        { path: 'install', page: InstallPage },
        { path: 'instances', page: InstancesPage },
        { path: '*', redirect: '/oncall/alerts' },
      ],
    },
  ],
});
