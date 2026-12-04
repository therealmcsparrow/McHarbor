// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

import { lazy } from 'react';
import { IconClipboardList } from '@tabler/icons-react';
import { PERM } from '@core/auth/permissionKeys';
import { SCROLL } from '@core/contracts/routes';
import { defineModule } from '@core/module/defineModule';

const AuditPage = lazy(() => import('./pages/AuditPage'));

export default defineModule({
  id: 'audit',
  namespaces: ['audit'],
  permissions: [PERM.AUDIT_EXPORT, PERM.AUDIT_VIEW, PERM.SETTINGS_MANAGE],
  commands: [{ order: 190, to: '/audit', labelKey: 'nav.audit', icon: IconClipboardList }],
  routes: [{ path: 'audit', page: AuditPage, handle: SCROLL.data }],
  nav: [
    {
      section: 'govern',
      order: 10,
      to: '/audit',
      labelKey: 'nav.audit',
      icon: IconClipboardList,
      permission: PERM.AUDIT_VIEW,
    },
  ],
});
