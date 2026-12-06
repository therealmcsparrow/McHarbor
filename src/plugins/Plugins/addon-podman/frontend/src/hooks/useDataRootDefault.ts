// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

import { PERM } from '@core/auth/permissionKeys';
import { usePermission } from '@core/auth/usePermission';
import { useDataRoot } from '@resources/hooks/useDataRoot';
import { useEnvironmentId } from '../host-env';

/**
 * The selected environment's data root ('' when none is set or it cannot be read) and whether the
 * caller may save a host folder at all: the server still refuses one without host_self.manage.
 */
export function useDataRootDefault(): { root: string; allowed: boolean } {
  const envId = useEnvironmentId();
  const { data } = useDataRoot(envId);
  const allowed = usePermission(PERM.HOST_SELF_MANAGE);
  return { root: data?.dataRoot ?? '', allowed };
}
