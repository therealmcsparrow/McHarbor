// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

import { lazy } from 'react';
import { SCROLL } from '@core/contracts/routes';
import { PERM } from '@core/auth/permissionKeys';
import { defineModule } from '@core/module/defineModule';

const ProfilePage = lazy(() => import('./pages/ProfilePage'));
const MFAEnrollmentRequiredPage = lazy(() => import('./pages/MFAEnrollmentRequiredPage'));

export default defineModule({
  id: 'profile',
  permissions: [PERM.ACCOUNT_SELF_MANAGE],
  routes: [
    { path: 'profile', page: ProfilePage, handle: SCROLL.page },
    // Root-mounted: AppLayout sits behind MFAEnrollmentGuard, which redirects here, so this
    // page under AppLayout would redirect to itself.
    { path: '/mfa-enrollment', page: MFAEnrollmentRequiredPage, mount: 'root' },
  ],
});
