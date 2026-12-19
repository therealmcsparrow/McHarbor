// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

import { useQuery } from '@tanstack/react-query';
import { api } from '@core/api/client';
import { useEnvironmentStore } from '@resources/stores/environment';
import type { LogWindow } from '../lineWindow';

/** Reads a container's logs: the last `tail` lines, or the lines inside the window. */
export function useContainerLogs(containerId: string, tail = 500, live = false, win?: LogWindow) {
  const envId = useEnvironmentStore((state) => state.currentId);
  // A window sends no tail: Docker applies tail before the time filter, which would empty a window
  // over older lines. The server bounds a window's size itself.

  return useQuery({
    queryKey: ['container-logs', envId, containerId, win ? 'window' : tail, win?.since ?? '', win?.until ?? ''],
    queryFn: () =>
      api
        .get<{ logs: string }>(`/containers/${containerId}/logs`, {
          timestamps: 'true',
          ...(win ? { since: win.since, until: win.until } : { tail: String(tail) }),
          ...(envId ? { env: envId } : {}),
        })
        .then((response) => response.data?.logs ?? ''),
    enabled: !!containerId,
    // Live mode re-polls the last `tail` lines from the containers HandleLogs, not the SSE
    // follow stream at /logs/{id}; that handler refuses a tail above 2000.
    refetchInterval: live ? 2_000 : false,
  });
}
