// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

import { useMutation, useQuery, useQueryClient } from '@tanstack/react-query';
import { useTranslation } from 'react-i18next';
import { api } from '@core/api/client';
import { assertSuccess } from '@resources/utils/api-mutation';
import { clusterParams, useSelectedCluster } from '../cluster-store';

/** A stack the host's stack importer recorded for a cluster and namespace, not applied yet. */
export type StackImport = {
  id: string;
  environmentId: string;
  clusterId: string;
  namespace: string;
  name: string;
  origin: string;
  objects: string[];
  createdBy: string;
  createdAt: string;
};

const IMPORTS_KEY = ['kubernetes', 'stack-imports'] as const;

/** The recorded stacks of the selected cluster. */
export function useStackImports() {
  const cluster = useSelectedCluster();
  return useQuery({
    queryKey: [...IMPORTS_KEY, cluster],
    queryFn: () =>
      api.get<StackImport[]>('/kubernetes/stack-imports', clusterParams(cluster)).then((r) => assertSuccess(r) ?? []),
  });
}

/** Applies a recorded stack to its cluster and namespace; a failure keeps the record. */
export function useApplyStackImport() {
  const { t } = useTranslation('kubernetes');
  const queryClient = useQueryClient();
  return useMutation({
    mutationFn: (id: string) =>
      api.post<unknown>(`/kubernetes/stack-imports/${encodeURIComponent(id)}/apply`).then(assertSuccess),
    meta: { success: t('stackImports.toast.applied') },
    onSettled: () => void queryClient.invalidateQueries({ queryKey: IMPORTS_KEY }),
  });
}

/** Discards a recorded stack that was never applied. */
export function useRemoveStackImport() {
  const { t } = useTranslation('kubernetes');
  const queryClient = useQueryClient();
  return useMutation({
    mutationFn: (id: string) =>
      api.del<unknown>(`/kubernetes/stack-imports/${encodeURIComponent(id)}`).then(assertSuccess),
    meta: { success: t('stackImports.toast.removed') },
    onSuccess: () => void queryClient.invalidateQueries({ queryKey: IMPORTS_KEY }),
  });
}
