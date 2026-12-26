// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

import { lazy } from 'react';
import { IconTargetArrow } from '@tabler/icons-react';
import { PERM } from '@core/auth/permissionKeys';
import { SCROLL } from '@core/contracts/routes';
import { defineModule } from '@core/module/defineModule';
import { AvailabilityRetentionCard } from './components/AvailabilityRetentionCard';
import { ContainerAvailabilitySlot, EnvironmentAvailabilitySlot } from './components/AvailabilitySlots';

const SlaTargetsPage = lazy(() => import('./pages/SlaTargetsPage'));

export default defineModule({
  id: 'availability',
  namespaces: ['availability'],
  permissions: [PERM.AVAILABILITY_MANAGE, PERM.AVAILABILITY_VIEW, PERM.SETTINGS_MANAGE, PERM.SETTINGS_VIEW],
  routes: [{ path: 'sla-targets', page: SlaTargetsPage, handle: SCROLL.data }],
  nav: [
    {
      section: 'operate',
      order: 91,
      to: '/sla-targets',
      labelKey: 'nav.slaTargets',
      icon: IconTargetArrow,
      permission: PERM.AVAILABILITY_VIEW,
    },
  ],
  slots: {
    // No slot permission: the card renders a denied viewer the key that unlocks it.
    'container.overview': [{ id: 'availability', order: 10, component: ContainerAvailabilitySlot }],
    'environment.overview': [{ id: 'availability', order: 10, component: EnvironmentAvailabilitySlot }],
    'settings.retention': [
      { id: 'availability', order: 10, component: AvailabilityRetentionCard, permission: PERM.SETTINGS_VIEW },
    ],
  },
});
