// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

import { lazy } from 'react';
import { IconFileImport } from '@tabler/icons-react';
import { PERM } from '@core/auth/permissionKeys';
import { SCROLL } from '@core/contracts/routes';
import { defineModule } from '@core/module/defineModule';

const ImportPage = lazy(() => import('./pages/ImportPage'));
const ImportReviewPage = lazy(() => import('./pages/ImportReviewPage'));

export default defineModule({
  id: 'importer',
  // The review reuses the stack .env import table, whose labels live in the stacks namespace.
  namespaces: ['importer', 'stacks'],
  permissions: [
    PERM.GIT_MANAGE,
    PERM.GITOPS_MANAGE,
    PERM.IMPORTS_MANAGE,
    PERM.SECRETS_MANAGE,
    PERM.SECRETS_MANAGE_GLOBAL,
    PERM.STACKS_MANAGE,
  ],
  commands: [{ order: 61, to: '/stacks/import', labelKey: 'nav.importStacks', icon: IconFileImport }],
  routes: [
    { path: 'stacks/import', page: ImportPage, handle: SCROLL.data },
    { path: 'stacks/import/:id', page: ImportReviewPage, handle: SCROLL.data },
  ],
  nav: [
    {
      section: 'docker',
      order: 21,
      to: '/stacks/import',
      labelKey: 'nav.importStacks',
      icon: IconFileImport,
      permission: PERM.IMPORTS_MANAGE,
    },
  ],
});
