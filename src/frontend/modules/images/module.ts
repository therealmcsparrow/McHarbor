// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

import { lazy } from 'react';
import { IconPhoto } from '@tabler/icons-react';
import { PERM } from '@core/auth/permissionKeys';
import { SCROLL } from '@core/contracts/routes';
import { defineModule } from '@core/module/defineModule';

const ImagesPage = lazy(() => import('./pages/ImagesPage'));
const ImageDetailPage = lazy(() => import('./pages/ImageDetailPage'));

export default defineModule({
  id: 'images',
  namespaces: ['images'],
  permissions: [PERM.IMAGES_DELETE, PERM.IMAGES_MANAGE, PERM.IMAGES_VIEW, PERM.SCANS_MANAGE, PERM.SCANS_VIEW],
  commands: [{ order: 30, to: '/images', labelKey: 'nav.images', icon: IconPhoto }],
  routes: [
    { path: 'images', page: ImagesPage, handle: SCROLL.data },
    { path: 'images/:id', page: ImageDetailPage, handle: SCROLL.pageFlush },
  ],
  nav: [
    {
      section: 'docker',
      order: 30,
      to: '/images',
      labelKey: 'nav.images',
      icon: IconPhoto,
      permission: PERM.IMAGES_VIEW,
    },
  ],
});
