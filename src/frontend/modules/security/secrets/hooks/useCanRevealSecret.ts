// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

import { PERM } from '@core/auth/permissionKeys';
import { usePermission } from '@core/auth/usePermission';
import { useSecretSettings } from '@resources/hooks/useSecrets';

/**
 * Mirrors the reveal gate: an approved elevation for secrets.reveal always reveals, and a
 * secrets.manage_global holder reveals too while solo reveal is on. `soloOff` is the one denial
 * worth explaining differently: the key is held, the setting is what refuses.
 */
export function useCanRevealSecret(): { canReveal: boolean; soloOff: boolean } {
  const elevated = usePermission(PERM.SECRETS_REVEAL);
  const admin = usePermission(PERM.SECRETS_MANAGE_GLOBAL);
  const { data: settings } = useSecretSettings(admin && !elevated);
  const solo = settings?.soloReveal === true;
  return { canReveal: elevated || (admin && solo), soloOff: !elevated && admin && !solo };
}
