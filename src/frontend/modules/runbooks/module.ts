// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

import { lazy } from 'react';
import { IconBook2 } from '@tabler/icons-react';
import { PERM } from '@core/auth/permissionKeys';
import { SCROLL } from '@core/contracts/routes';
import { defineModule } from '@core/module/defineModule';

const RunbooksPage = lazy(() => import('./pages/RunbooksPage'));
const RunbookEditRedirect = lazy(() => import('./pages/RunbookEditRedirect'));

export default defineModule({
  id: 'runbooks',
  namespaces: ['runbooks'],
  permissions: [PERM.RUNBOOKS_AUTOMATE, PERM.RUNBOOKS_MANAGE, PERM.RUNBOOKS_VIEW],
  routes: [
    { path: 'runbooks', page: RunbooksPage, handle: SCROLL.data },
    { path: 'runbooks/:id', page: RunbookEditRedirect, handle: SCROLL.page },
  ],
  nav: [
    {
      section: 'operate',
      order: 80,
      to: '/runbooks',
      labelKey: 'nav.runbooks',
      icon: IconBook2,
      permission: PERM.RUNBOOKS_VIEW,
    },
  ],
});
