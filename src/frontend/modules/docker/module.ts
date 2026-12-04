// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

import { lazy } from 'react';
import { IconBrandDocker } from '@tabler/icons-react';
import { SCROLL } from '@core/contracts/routes';
import { PERM } from '@core/auth/permissionKeys';
import { defineModule } from '@core/module/defineModule';

const DockerPage = lazy(() => import('./pages/DockerPage'));

export default defineModule({
  id: 'docker',
  namespaces: ['docker'],
  permissions: [PERM.HOST_VIEW, PERM.REGISTRY_MANAGE, PERM.REGISTRY_VIEW],
  commands: [{ order: 300, to: '/docker', labelKey: 'nav.docker', icon: IconBrandDocker }],
  routes: [{ path: 'docker', page: DockerPage, handle: SCROLL.page }],
  nav: [{ section: 'dock', order: 10, to: '/docker', labelKey: 'nav.docker', icon: IconBrandDocker }],
});
