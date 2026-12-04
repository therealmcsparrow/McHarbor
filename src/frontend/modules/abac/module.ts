// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

import { lazy } from 'react';
import { SCROLL } from '@core/contracts/routes';
import { defineModule } from '@core/module/defineModule';

const PoliciesPage = lazy(() => import('./pages/PoliciesPage'));

export default defineModule({
  id: 'abac',
  namespaces: ['abac'],
  routes: [{ path: 'security/policies', page: PoliciesPage, handle: SCROLL.page }],
});
