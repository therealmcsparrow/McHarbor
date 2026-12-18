// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

import { useMutation, useQuery, useQueryClient } from '@tanstack/react-query';
import { useTranslation } from 'react-i18next';
import { api } from '@core/api/client';
import { assertSuccess } from '@resources/utils/api-mutation';
import { clusterParams, clusterSuffix, useSelectedCluster } from '../cluster-store';
import type {
  PolicyOverview,
  PolicyPackInfo,
  PolicyPreview,
  PolicyRequest,
  PssLevel,
  RevertRequest,
} from '../policy-types';

const POLICY_KEY = ['kubernetes', 'policies'] as const;

// The backend caches a check for 60 s, so polling faster would only re-read memory.
const POLL_MS = 60_000;

function useInvalidatePolicies() {
  const queryClient = useQueryClient();
  return () => queryClient.invalidateQueries({ queryKey: POLICY_KEY });
}

export function usePolicyOverview(target: PssLevel) {
  const cluster = useSelectedCluster();
  return useQuery({
    queryKey: [...POLICY_KEY, 'overview', cluster, target],
    queryFn: () =>
      api
        .get<PolicyOverview>('/kubernetes/policies', { ...clusterParams(cluster), target })
        .then(assertSuccess),
    refetchInterval: POLL_MS,
  });
}

export function usePolicyPacks() {
  return useQuery({
    queryKey: [...POLICY_KEY, 'packs'],
    queryFn: () => api.get<PolicyPackInfo[]>('/kubernetes/policies/packs').then(assertSuccess),
    staleTime: Infinity,
  });
}

// The preview is a dry run on the server, so it is a mutation rather than a cached read.
export function usePolicyPreview() {
  const cluster = useSelectedCluster();
  return useMutation({
    mutationFn: (req: PolicyRequest) =>
      api.post<PolicyPreview>(`/kubernetes/policies/preview${clusterSuffix(cluster)}`, req).then(assertSuccess),
    meta: { inlineError: true },
  });
}

export function useApplyPolicy() {
  const { t } = useTranslation('kubernetes');
  const cluster = useSelectedCluster();
  const invalidate = useInvalidatePolicies();
  return useMutation({
    mutationFn: (req: PolicyRequest) =>
      api.post(`/kubernetes/policies/apply${clusterSuffix(cluster)}`, req).then(assertSuccess),
    meta: { success: t('policies.toast.applied'), inlineError: true },
    onSuccess: invalidate,
  });
}

export function useRevertPolicy() {
  const { t } = useTranslation('kubernetes');
  const cluster = useSelectedCluster();
  const invalidate = useInvalidatePolicies();
  return useMutation({
    mutationFn: (req: RevertRequest) =>
      api.post(`/kubernetes/policies/revert${clusterSuffix(cluster)}`, req).then(assertSuccess),
    meta: { success: t('policies.toast.reverted'), inlineError: true },
    onSuccess: invalidate,
  });
}
