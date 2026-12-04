// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

import { lazy } from 'react';
import { IconBell } from '@tabler/icons-react';
import { SCROLL } from '@core/contracts/routes';
import { defineModule } from '@core/module/defineModule';

const NotificationsPage = lazy(() => import('./pages/NotificationsPage'));

export default defineModule({
  id: 'notifications',
  commands: [{ order: 310, to: '/notifications', labelKey: 'nav.notifications', icon: IconBell }],
  routes: [{ path: 'notifications', page: NotificationsPage, handle: SCROLL.data }],
  nav: [{ section: 'dock', order: 20, to: '/notifications', labelKey: 'nav.notifications', icon: IconBell }],
});
