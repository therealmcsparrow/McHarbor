// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

import { useQuery } from '@tanstack/react-query';
import { api } from '@core/api/client';
import { assertSuccess } from '@resources/utils/api-mutation';

/** Mirrors the GET /api/data-root/{envId} body; an empty `dataRoot` means no default is set. */
export type DataRootState = {
  environmentId: string;
  dataRoot: string;
  graceHours: number;
  suggestedRoot: string;
  suggestedPlatform: string;
  appliedRoot: string;
  appliedAt: string;
  lastErrorCode: string;
  supported: boolean;
  /** Why `supported` is false: connection_type, agent_offline or agent_unsupported. */
  reason?: string;
  /** True while a data move runs on the environment; the root cannot change meanwhile. */
  moveRunning: boolean;
};

export const dataRootQueryKey = (envId: string) => ['data-root', envId] as const;

/** Reads one environment's data root; disabled without an environment id. */
export function useDataRoot(envId: string, enabled = true) {
  return useQuery({
    queryKey: dataRootQueryKey(envId),
    queryFn: () => api.get<DataRootState>(`/data-root/${envId}`).then(assertSuccess),
    enabled: enabled && envId !== '',
    retry: false,
  });
}

function trimSlashes(part: string): string {
  return part.replace(/^\/+|\/+$/g, '');
}

/** The host path a workload gets under the root: `<root>/<workload>[/<sub>]`, the server's own layout. */
export function dataRootPreview(root: string, workload: string, sub = ''): string {
  const tail = [workload, sub].map(trimSlashes).filter((part) => part !== '');
  return [root.replace(/\/+$/, ''), ...tail].join('/');
}
