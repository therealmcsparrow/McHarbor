// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

import { lazy } from 'react';
import { IconHammer } from '@tabler/icons-react';
import { PERM } from '@core/auth/permissionKeys';
import { SCROLL } from '@core/contracts/routes';
import { defineModule } from '@core/module/defineModule';

const BuildsPage = lazy(() => import('./pages/BuildsPage'));

export default defineModule({
  id: 'builds',
  // scans.view gates the SBOM link in BuildRunOutcomes; stacks.manage gates the redeploy option in BuildEditorDialog.
  permissions: [PERM.BUILDS_DELETE, PERM.BUILDS_MANAGE, PERM.BUILDS_VIEW, PERM.SCANS_VIEW, PERM.STACKS_MANAGE],
  commands: [{ order: 170, to: '/builds', labelKey: 'nav.builds', icon: IconHammer, permission: PERM.BUILDS_VIEW }],
  routes: [{ path: 'builds', page: BuildsPage, handle: SCROLL.data }],
  nav: [
    {
      section: 'deliver',
      order: 40,
      to: '/builds',
      labelKey: 'nav.builds',
      icon: IconHammer,
      permission: PERM.BUILDS_VIEW,
    },
  ],
});
