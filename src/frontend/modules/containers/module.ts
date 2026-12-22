// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

import { lazy } from 'react';
import { IconArchive, IconBox } from '@tabler/icons-react';
import { PERM } from '@core/auth/permissionKeys';
import { SCROLL } from '@core/contracts/routes';
import { defineModule } from '@core/module/defineModule';

const ContainersPage = lazy(() => import('./pages/ContainersPage'));
const ContainerDetailPage = lazy(() => import('./pages/ContainerDetailPage'));
const ContainerEditPage = lazy(() => import('./pages/ContainerEditPage'));
const BackupsPage = lazy(() => import('./pages/BackupsPage'));

export default defineModule({
  id: 'containers',
  namespaces: ['containers'],
  permissions: [
    PERM.AUTOHEAL_MANAGE,
    PERM.AUTOHEAL_VIEW,
    PERM.BACKUPS_DELETE,
    PERM.BACKUPS_DOWNLOAD,
    PERM.BACKUPS_MANAGE,
    PERM.BACKUPS_VIEW,
    PERM.CONTAINERS_DEBUG_SHELL,
    PERM.CONTAINERS_DELETE,
    PERM.CONTAINERS_MANAGE,
    PERM.CONTAINERS_VIEW,
    PERM.HOST_VIEW,
    PERM.RESTORE_RUN,
    PERM.RESTORE_VIEW,
    PERM.SCANS_VIEW,
    PERM.SECRETS_MOUNT_VIEW,
    PERM.SECRETS_REVEAL,
    PERM.SETTINGS_VIEW,
    PERM.STACKS_MANAGE,
    PERM.TERMINAL_ACCESS,
  ],
  commands: [
    { order: 20, to: '/containers', labelKey: 'nav.containers', icon: IconBox },
    { order: 110, to: '/backups', labelKey: 'nav.backups', icon: IconArchive },
  ],
  routes: [
    { path: 'containers', page: ContainersPage, handle: SCROLL.data },
    { path: 'containers/:id', page: ContainerDetailPage, handle: { scroll: 'data', padded: false, sidebar: true } },
    { path: 'containers/:id/edit', page: ContainerEditPage, handle: SCROLL.pageFlush },
    { path: 'backups', page: BackupsPage, handle: SCROLL.page },
  ],
  nav: [
    {
      section: 'docker',
      order: 10,
      to: '/containers',
      labelKey: 'nav.containers',
      icon: IconBox,
      permission: PERM.CONTAINERS_VIEW,
    },
    {
      section: 'operate',
      order: 50,
      to: '/backups',
      labelKey: 'nav.backups',
      icon: IconArchive,
      permission: PERM.BACKUPS_VIEW,
    },
  ],
});
