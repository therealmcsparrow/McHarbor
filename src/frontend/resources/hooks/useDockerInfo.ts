// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

import { useQuery } from '@tanstack/react-query';
import { api } from '@core/api/client';
import { PERM } from '@core/auth/permissionKeys';
import { usePermission } from '@core/auth/usePermission';
import { useEnvironmentStore } from '@resources/stores/environment';
import { useEnvironmentUploadActive } from '@resources/stores/upload-activity';
import type { DockerSystemInfo } from '@core/types/docker';

import { assertSuccess } from '@resources/utils/api-mutation';

export function useDockerInfo(enabled = true) {
  const envId = useEnvironmentStore((s) => s.currentId);
  // The route needs environments.view or containers.view; without either there is nothing to ask for.
  const allowed = usePermission([PERM.ENVIRONMENTS_VIEW, PERM.CONTAINERS_VIEW]);
  const uploadActive = useEnvironmentUploadActive(envId);
  return useQuery({
    queryKey: ['docker-info', envId],
    queryFn: () => api.get<DockerSystemInfo>('/docker/info', envId ? { env: envId } : {}).then(assertSuccess),
    refetchInterval: uploadActive ? false : 60_000,
    enabled: enabled && allowed && !uploadActive,
  });
}
