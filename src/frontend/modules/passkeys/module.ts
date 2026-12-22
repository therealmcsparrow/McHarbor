// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

import { PERM } from '@core/auth/permissionKeys';
import { defineModule } from '@core/module/defineModule';
import { MyPasskeysSection } from './components/MyPasskeysSection';
import { PasskeyAddressCard } from './components/PasskeyAddressCard';
import { UserPasskeysCard } from './components/UserPasskeysCard';

export default defineModule({
  id: 'passkeys',
  namespaces: ['passkeys'],
  permissions: [PERM.SETTINGS_VIEW, PERM.SETTINGS_MANAGE, PERM.USERS_VIEW, PERM.USERS_MANAGE],
  slots: {
    'profile.security': [{ id: 'passkeys', order: 10, component: MyPasskeysSection }],
    'user.account': [{ id: 'passkeys', order: 10, component: UserPasskeysCard, permission: PERM.USERS_VIEW }],
    'settings.security': [{ id: 'passkeys', order: 20, component: PasskeyAddressCard, permission: PERM.SETTINGS_VIEW }],
  },
});
