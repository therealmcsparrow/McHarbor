// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

import { lazy } from 'react';
import { IconSettings, IconInfoCircle } from '@tabler/icons-react';
import { SCROLL } from '@core/contracts/routes';
import { PERM } from '@core/auth/permissionKeys';
import { defineModule } from '@core/module/defineModule';
import { UpdateCheckBanner } from './components/UpdateCheckBanner';
import { DemoModeShellBanner, LicenseShellBanner } from './shellBanners';

const SettingsPage = lazy(() => import('./pages/SettingsPage'));
const EncryptionPanel = lazy(() =>
  import('./encryption/components/EncryptionPanel').then((m) => ({ default: m.EncryptionPanel })),
);
const DatabaseSetupPage = lazy(() => import('./database/pages/DatabaseSetupPage'));

export default defineModule({
  id: 'settings',
  namespaces: ['configsync', 'database', 'demo', 'encryption', 'instancebackup', 'license', 'settings'],
  permissions: [
    PERM.AI_ASSISTANT_ACT,
    PERM.AI_ASSISTANT_MANAGE,
    PERM.AI_ASSISTANT_VIEW,
    PERM.ALERTS_DELETE,
    PERM.ALERTS_MANAGE,
    PERM.ALERTS_VIEW,
    PERM.AUDIT_VIEW,
    PERM.BACKUPS_DELETE,
    PERM.BACKUPS_MANAGE,
    PERM.BACKUPS_VIEW,
    PERM.COMMUNICATIONS_MANAGE,
    PERM.COMMUNICATIONS_VIEW,
    PERM.CONFIG_SYNC_MANAGE,
    PERM.CONFIG_SYNC_VIEW,
    PERM.DATABASE_MANAGE,
    PERM.DATABASE_VIEW,
    PERM.ENCRYPTION_ROTATE,
    PERM.ENVIRONMENTS_MANAGE,
    PERM.HOST_SELF_VIEW,
    PERM.INSTANCE_BACKUP_MANAGE,
    PERM.INSTANCE_BACKUP_RESTORE,
    PERM.INSTANCE_BACKUP_VIEW,
    PERM.LICENSE_MANAGE,
    PERM.LICENSE_VIEW,
    PERM.METRICS_SCRAPE,
    PERM.PLUGINS_VIEW,
    PERM.RESTORE_RUN,
    PERM.RESTORE_VIEW,
    PERM.SCHEDULES_DELETE,
    PERM.SCHEDULES_MANAGE,
    PERM.SCHEDULES_VIEW,
    PERM.SETTINGS_MANAGE,
    PERM.SETTINGS_VIEW,
    PERM.STORAGE_LOCATIONS_DELETE,
    PERM.STORAGE_LOCATIONS_MANAGE,
    PERM.STORAGE_LOCATIONS_VIEW,
    PERM.SYSTEM_DEMO,
    PERM.SYSTEM_MANAGE,
    PERM.UPDATES_MANAGE,
    PERM.UPDATES_VIEW,
    PERM.WEBHOOKS_DELETE,
    PERM.WEBHOOKS_MANAGE,
    PERM.WEBHOOKS_VIEW,
  ],
  commands: [
    { order: 330, to: '/settings', labelKey: 'nav.settings', icon: IconSettings },
    { order: 340, to: '/settings?tab=about', labelKey: 'about.menuItem', icon: IconInfoCircle },
  ],
  routes: [
    { path: 'settings', page: SettingsPage, handle: SCROLL.page },
    { path: '/setup/database', page: DatabaseSetupPage, handle: { scroll: 'data' }, mount: 'auth' },
  ],
  nav: [{ section: 'dock', order: 40, to: '/settings', labelKey: 'nav.settings', icon: IconSettings }],
  slots: {
    'security.encryption': [
      { id: 'encryption-keys', order: 5, component: EncryptionPanel, permission: PERM.SETTINGS_VIEW },
    ],
    'app.afterHeader': [{ id: 'update-check', order: 10, component: UpdateCheckBanner }],
    'app.banner': [
      { id: 'license', order: 10, component: LicenseShellBanner },
      { id: 'demo-mode', order: 40, component: DemoModeShellBanner },
    ],
  },
});
