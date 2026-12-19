// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

import { lazy } from 'react';
import { PERM } from '@core/auth/permissionKeys';
import { SCROLL } from '@core/contracts/routes';
import { defineModule } from '@core/module/defineModule';
import { MoveHostCard } from './components/MoveHostCard';

const MigratePage = lazy(() => import('./pages/MigratePage'));

export default defineModule({
  id: 'envmigrate',
  namespaces: ['envmigrate'],
  permissions: [PERM.ENVIRONMENTS_MIGRATE, PERM.ENVIRONMENTS_MANAGE, PERM.INSTANCE_BACKUP_MANAGE],
  routes: [{ path: 'environments/:id/migrate', page: MigratePage, handle: SCROLL.data }],
  slots: {
    'environment.overview': [
      { id: 'envmigrate', order: 90, component: MoveHostCard, permission: PERM.ENVIRONMENTS_MIGRATE },
    ],
  },
});
