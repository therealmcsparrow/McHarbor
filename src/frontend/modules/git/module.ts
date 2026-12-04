// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

import { lazy } from 'react';
import { IconGitBranch } from '@tabler/icons-react';
import { PERM } from '@core/auth/permissionKeys';
import { SCROLL } from '@core/contracts/routes';
import { defineModule } from '@core/module/defineModule';

const GitPage = lazy(() => import('./pages/GitPage'));

export default defineModule({
  id: 'git',
  permissions: [PERM.GIT_MANAGE, PERM.GIT_VIEW],
  commands: [{ order: 150, to: '/git', labelKey: 'nav.git', icon: IconGitBranch }],
  routes: [{ path: 'git', page: GitPage, handle: SCROLL.data }],
  nav: [
    { section: 'deliver', order: 20, to: '/git', labelKey: 'nav.git', icon: IconGitBranch, permission: PERM.GIT_VIEW },
  ],
});
