// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

import { PERM } from '@core/auth/permissionKeys';
import { defineModule } from '@core/module/defineModule';
import { AvailabilityRetentionCard } from './components/AvailabilityRetentionCard';
import { ContainerAvailabilitySlot, EnvironmentAvailabilitySlot } from './components/AvailabilitySlots';

export default defineModule({
  id: 'availability',
  namespaces: ['availability'],
  permissions: [PERM.AVAILABILITY_VIEW, PERM.SETTINGS_MANAGE, PERM.SETTINGS_VIEW],
  slots: {
    // No slot permission: the card renders a denied viewer the key that unlocks it.
    'container.overview': [{ id: 'availability', order: 10, component: ContainerAvailabilitySlot }],
    'environment.overview': [{ id: 'availability', order: 10, component: EnvironmentAvailabilitySlot }],
    'settings.retention': [
      { id: 'availability', order: 10, component: AvailabilityRetentionCard, permission: PERM.SETTINGS_VIEW },
    ],
  },
});
