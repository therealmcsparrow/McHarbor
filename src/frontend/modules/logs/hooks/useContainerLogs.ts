// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

import { useQuery } from '@tanstack/react-query';
import { api } from '@core/api/client';
import { useEnvironmentStore } from '@resources/stores/environment';

export function useContainerLogs(containerId: string, tail = 500, live = false) {
  const envId = useEnvironmentStore((state) => state.currentId);

  return useQuery({
    queryKey: ['container-logs', envId, containerId, tail],
    queryFn: () =>
      api
        .get<{ logs: string }>(`/containers/${containerId}/logs`, {
          tail: String(tail),
          timestamps: 'true',
          ...(envId ? { env: envId } : {}),
        })
        .then((response) => response.data?.logs ?? ''),
    enabled: !!containerId,
    // Live mode re-polls the last `tail` lines from the containers HandleLogs, not the SSE
    // follow stream at /logs/{id}; that handler refuses a tail above 2000.
    refetchInterval: live ? 2_000 : false,
  });
}
