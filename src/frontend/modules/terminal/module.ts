// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

import { lazy } from 'react';
import { IconTerminal } from '@tabler/icons-react';
import { PERM } from '@core/auth/permissionKeys';
import { SCROLL } from '@core/contracts/routes';
import { defineModule } from '@core/module/defineModule';

const TerminalPage = lazy(() => import('./pages/TerminalPage'));

export default defineModule({
  id: 'terminal',
  namespaces: ['terminal'],
  permissions: [PERM.TERMINAL_ACCESS],
  commands: [{ order: 70, to: '/terminal', labelKey: 'nav.terminal', icon: IconTerminal }],
  routes: [{ path: 'terminal', page: TerminalPage, handle: SCROLL.data }],
  nav: [
    {
      section: 'operate',
      order: 20,
      to: '/terminal',
      labelKey: 'nav.terminal',
      icon: IconTerminal,
      permission: PERM.TERMINAL_ACCESS,
    },
  ],
});
