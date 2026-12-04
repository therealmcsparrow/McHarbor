// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

import { lazy } from 'react';
import { IconLayoutDashboard } from '@tabler/icons-react';
import { PERM } from '@core/auth/permissionKeys';
import { SCROLL } from '@core/contracts/routes';
import { defineModule } from '@core/module/defineModule';
import { PluginWidgetBridge } from './components/PluginWidgetBridge';
import { DASHBOARD_WIDGET_CONTRIBUTIONS } from './widgets/components';

const DashboardPage = lazy(() => import('./pages/DashboardPage'));

export default defineModule({
  id: 'dashboard',
  namespaces: ['dashboard'],
  permissions: [PERM.DASHBOARD_VIEW, PERM.WIDGETS_MANAGE],
  commands: [{ order: 10, to: '/dashboard', labelKey: 'nav.dashboard', icon: IconLayoutDashboard }],
  routes: [{ path: 'dashboard', page: DashboardPage, handle: SCROLL.dataFlush }],
  nav: [
    {
      section: 'dashboard',
      order: 10,
      to: '/dashboard',
      labelKey: 'nav.dashboard',
      icon: IconLayoutDashboard,
      permission: PERM.DASHBOARD_VIEW,
    },
  ],
  slots: {
    'dashboard.widget': DASHBOARD_WIDGET_CONTRIBUTIONS,
    'app.pluginBridge': [{ id: 'widgets', order: 10, component: PluginWidgetBridge }],
  },
});
