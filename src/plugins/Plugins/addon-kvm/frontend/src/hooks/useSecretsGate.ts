// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

import { usePermissionGate } from '@resources/hooks/usePermissionGate';
import { SECRETS_PERM } from '../permissions';

/**
 * Whether the vault pickers may be used: secrets.view to list names and secrets.reveal to have a
 * value copied into the guest. usePermissionGate with an array means "any", so the two are gated
 * apart and the first missing key is the one the tooltip names.
 */
export function useSecretsGate() {
  const view = usePermissionGate(SECRETS_PERM.VIEW);
  const reveal = usePermissionGate(SECRETS_PERM.REVEAL);
  return view.allowed ? reveal : view;
}
