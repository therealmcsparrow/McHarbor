// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

import { useMutation, useQuery, useQueryClient } from '@tanstack/react-query';
import { api } from '@core/api/client';
import { assertSuccess } from '@resources/utils/api-mutation';
import type { Locations } from '../types';
import type { PoolMoveStatus } from './usePoolMove';

export type LocationRootKind = 'vm' | 'ct' | 'image';

export interface LocationsMovePlan {
  environmentId: string;
  moves: { kind: LocationRootKind; from: string; to: string }[];
  entries: number;
  bytes: number;
  runningGuests: string[];
}

/** The server reuses the pool-move job shape for a locations move. */
export type LocationsMoveStatus = PoolMoveStatus;

type LocationPaths = Pick<Locations, 'vmPath' | 'diskPath' | 'imagePath'>;

const KEYS = {
  plan: (envId: string, body: LocationPaths) =>
    ['compute', 'locations', envId, 'move', 'plan', body.vmPath, body.diskPath, body.imagePath] as const,
  status: (envId: string) => ['compute', 'locations', envId, 'move', 'status'] as const,
};

export function useLocationsMovePlan(envId: string, body: LocationPaths) {
  return useQuery({
    queryKey: KEYS.plan(envId, body),
    enabled: Boolean(envId),
    staleTime: 0,
    retry: false,
    refetchOnWindowFocus: false,
    queryFn: async () =>
      assertSuccess(await api.post<LocationsMovePlan>(`/compute/locations/${envId}/move/plan`, body)),
  });
}

export function useLocationsMoveStatus(envId: string, active: boolean) {
  return useQuery({
    queryKey: KEYS.status(envId),
    enabled: active && Boolean(envId),
    refetchInterval: active ? 1000 : false,
    queryFn: async () => assertSuccess(await api.get<LocationsMoveStatus>(`/compute/locations/${envId}/move`)),
  });
}

export function useStartLocationsMove() {
  const queryClient = useQueryClient();
  return useMutation({
    mutationFn: async (input: { envId: string; body: LocationPaths }) =>
      assertSuccess(await api.post<LocationsMoveStatus>(`/compute/locations/${input.envId}/move`, input.body)),
    onSettled: (_data, _error, input) => {
      void queryClient.invalidateQueries({ queryKey: KEYS.status(input.envId) });
    },
  });
}
