// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

import { lazy } from 'react';
import { IconShieldSearch } from '@tabler/icons-react';
import { PERM } from '@core/auth/permissionKeys';
import { SCROLL } from '@core/contracts/routes';
import { defineModule } from '@core/module/defineModule';

const LeakScanPage = lazy(() => import('./pages/LeakScanPage'));
const LeakScanSettingsPage = lazy(() => import('./pages/LeakScanSettingsPage'));

export default defineModule({
  id: 'leakscan',
  namespaces: ['leakscan'],
  permissions: [
    PERM.CONTAINERS_VIEW,
    PERM.LEAKSCAN_VIEW,
    PERM.LEAKSCAN_MANAGE,
    PERM.SECRETS_MANAGE,
    PERM.STACKS_MANAGE,
  ],
  commands: [
    {
      order: 207,
      to: '/security/leaks',
      labelKey: 'nav.leakScan',
      icon: IconShieldSearch,
      permission: PERM.LEAKSCAN_VIEW,
    },
  ],
  routes: [
    { path: 'security/leaks', page: LeakScanPage, handle: SCROLL.data },
    { path: 'security/leaks/settings', page: LeakScanSettingsPage, handle: SCROLL.page },
  ],
  nav: [
    {
      section: 'govern',
      order: 27,
      to: '/security/leaks',
      labelKey: 'nav.leakScan',
      icon: IconShieldSearch,
      permission: PERM.LEAKSCAN_VIEW,
    },
  ],
});
