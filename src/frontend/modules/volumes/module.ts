// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

import { lazy } from 'react';
import { IconDeviceFloppy } from '@tabler/icons-react';
import { PERM } from '@core/auth/permissionKeys';
import { SCROLL } from '@core/contracts/routes';
import { defineModule } from '@core/module/defineModule';

const VolumesPage = lazy(() => import('./pages/VolumesPage'));
const VolumeDetailPage = lazy(() => import('./pages/VolumeDetailPage'));

export default defineModule({
  id: 'volumes',
  namespaces: ['volumes'],
  permissions: [PERM.VOLUMES_BROWSE, PERM.VOLUMES_DELETE, PERM.VOLUMES_MANAGE, PERM.VOLUMES_VIEW, PERM.VOLUMES_WRITE],
  commands: [{ order: 40, to: '/volumes', labelKey: 'nav.volumes', icon: IconDeviceFloppy }],
  routes: [
    { path: 'volumes', page: VolumesPage, handle: SCROLL.data },
    { path: 'volumes/:name', page: VolumeDetailPage, handle: SCROLL.pageFlush },
  ],
  nav: [
    {
      section: 'docker',
      order: 40,
      to: '/volumes',
      labelKey: 'nav.volumes',
      icon: IconDeviceFloppy,
      permission: PERM.VOLUMES_VIEW,
    },
  ],
});
