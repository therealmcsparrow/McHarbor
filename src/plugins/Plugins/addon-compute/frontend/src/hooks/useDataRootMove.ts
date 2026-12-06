// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

import { useQuery } from '@tanstack/react-query';
import { api } from '@core/api/client';
import { assertSuccess } from '@resources/utils/api-mutation';
import type { DataRootMovePhase, DataRootMoveStatus } from '../types';

// The gates advance on the server's own clock; polling only while one is open keeps an idle
// host page from asking every few seconds.
const OPEN_PHASES: DataRootMovePhase[] = ['copying', 'switched', 'grace', 'purging'];

export function useDataRootMove(envId: string | undefined) {
  return useQuery({
    queryKey: ['compute', 'data-root-move', envId ?? ''],
    queryFn: async () =>
      assertSuccess(
        await api.get<DataRootMoveStatus>(`/compute/data-root/status?env=${encodeURIComponent(envId ?? '')}`),
      ),
    enabled: Boolean(envId),
    refetchInterval: (query) => (query.state.data && OPEN_PHASES.includes(query.state.data.phase) ? 15_000 : false),
  });
}
