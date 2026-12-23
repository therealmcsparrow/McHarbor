// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

import { lazy } from 'react';
import { PERM } from '@core/auth/permissionKeys';
import { defineModule } from '@core/module/defineModule';
import { SealBanner } from './components/SealBanner';
import { SealPanel } from './components/SealPanel';

const UnsealPage = lazy(() => import('./pages/UnsealPage'));

export default defineModule({
  id: 'unseal',
  namespaces: ['unseal'],
  permissions: [PERM.SEAL_MANAGE, PERM.SETTINGS_VIEW],
  // The unseal page is pre-auth: a sealed node cannot sign in an admin who uses TOTP.
  routes: [{ mount: 'auth', path: '/unseal', page: UnsealPage, handle: { scroll: 'data' } }],
  slots: {
    'app.banner': [{ id: 'seal', order: 5, component: SealBanner }],
    'security.encryption': [{ id: 'seal', order: 10, component: SealPanel, permission: PERM.SETTINGS_VIEW }],
  },
});
