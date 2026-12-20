// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

import { useMutation, useQuery, useQueryClient } from '@tanstack/react-query';
import { useTranslation } from 'react-i18next';
import { api } from '@core/api/client';
import { assertSuccess } from '@resources/utils/api-mutation';
import { clusterParams, clusterSuffix, useSelectedCluster } from '../cluster-store';
import type { DataRoot, DataRootRequest, TemplateResult, TemplateSpec } from '../deploy-types';
import type { KubernetesSummary } from '../types';

const DEPLOY_KEY = ['kubernetes', 'deploy'] as const;

/** The cluster's data root, or `set: false` when templates use the default StorageClass. */
export function useDataRoot() {
  const cluster = useSelectedCluster();
  return useQuery({
    queryKey: [...DEPLOY_KEY, 'data-root', cluster],
    queryFn: () => api.get<DataRoot>('/kubernetes/data-root', clusterParams(cluster)).then(assertSuccess),
  });
}

/** Namespace and node names for the pickers, from the summary the other pages already read. */
export function useClusterNames() {
  const cluster = useSelectedCluster();
  return useQuery({
    queryKey: ['kubernetes', 'summary', cluster],
    queryFn: () => api.get<KubernetesSummary>('/kubernetes/summary', clusterParams(cluster)).then(assertSuccess),
    select: (summary) => ({
      namespaces: summary.namespaces.map((row) => String(row.name ?? '')).filter(Boolean),
      nodes: summary.nodes.map((row) => String(row.name ?? '')).filter(Boolean),
    }),
  });
}

/** Sets or clears the root; the server checks the folder on the node before it stores anything. */
export function useSetDataRoot() {
  const { t } = useTranslation('kubernetes');
  const cluster = useSelectedCluster();
  const queryClient = useQueryClient();
  return useMutation({
    mutationFn: (req: DataRootRequest) =>
      api.put<DataRoot>(`/kubernetes/data-root${clusterSuffix(cluster)}`, req).then(assertSuccess),
    meta: { success: t('deploy.dataRoot.toast.saved'), inlineError: true },
    onSuccess: () => queryClient.invalidateQueries({ queryKey: [...DEPLOY_KEY, 'data-root'] }),
  });
}

// The preview is a dry run on the server, so it is a mutation rather than a cached read.
export function usePreviewTemplate() {
  const cluster = useSelectedCluster();
  return useMutation({
    mutationFn: (spec: TemplateSpec) =>
      api
        .post<TemplateResult>(`/kubernetes/templates/deployment/preview${clusterSuffix(cluster)}`, spec)
        .then(assertSuccess),
    meta: { inlineError: true },
  });
}

export function useDeployTemplate() {
  const { t } = useTranslation('kubernetes');
  const cluster = useSelectedCluster();
  const queryClient = useQueryClient();
  return useMutation({
    mutationFn: (spec: TemplateSpec) =>
      api.post<TemplateResult>(`/kubernetes/templates/deployment${clusterSuffix(cluster)}`, spec).then(assertSuccess),
    meta: { success: t('deploy.template.toast.deployed'), inlineError: true },
    onSuccess: () => queryClient.invalidateQueries({ queryKey: ['kubernetes', 'summary'] }),
  });
}
