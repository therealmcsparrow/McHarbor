// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

import { useMutation, useQuery, useQueryClient } from '@tanstack/react-query';
import { useTranslation } from 'react-i18next';
import { api } from '@core/api/client';
import { assertSuccess } from '@resources/utils/api-mutation';
import { clusterParams, clusterSuffix, useSelectedCluster } from '../cluster-store';
import type {
  ArgoApplicationDetail,
  ArgoDiff,
  ArgoList,
  ArgoRef,
  ArgoSettings,
  ArgoSettingsInput,
  ArgoSyncVars,
  FluxList,
  FluxRef,
} from '../gitops-types';

const GITOPS_KEY = ['kubernetes', 'gitops'] as const;

// The backend caches each list for 15 s, so polling faster would only re-read memory.
const POLL_MS = 15_000;

const argoBase = '/kubernetes/gitops/argocd/applications';
const fluxBase = '/kubernetes/gitops/flux';

function useInvalidateGitOps() {
  const queryClient = useQueryClient();
  return () => queryClient.invalidateQueries({ queryKey: GITOPS_KEY });
}

export function useArgoApplications() {
  const cluster = useSelectedCluster();
  return useQuery({
    queryKey: [...GITOPS_KEY, 'argocd', cluster],
    queryFn: () => api.get<ArgoList>(argoBase, clusterParams(cluster)).then(assertSuccess),
    refetchInterval: POLL_MS,
  });
}

export function useArgoApplication(ref: ArgoRef | null) {
  const cluster = useSelectedCluster();
  return useQuery({
    queryKey: [...GITOPS_KEY, 'argocd', cluster, ref?.namespace, ref?.name],
    enabled: Boolean(ref),
    queryFn: () =>
      api
        .get<ArgoApplicationDetail>(`${argoBase}/${ref?.namespace}/${ref?.name}`, clusterParams(cluster))
        .then(assertSuccess),
  });
}

export function useArgoDiff(ref: ArgoRef | null, enabled: boolean) {
  const cluster = useSelectedCluster();
  return useQuery({
    queryKey: [...GITOPS_KEY, 'argocd-diff', cluster, ref?.namespace, ref?.name],
    enabled: Boolean(ref) && enabled,
    queryFn: () =>
      api.get<ArgoDiff>(`${argoBase}/${ref?.namespace}/${ref?.name}/diff`, clusterParams(cluster)).then(assertSuccess),
  });
}

/** Asks for the diff with Helm values shown; the server audits every call and still masks credentials. */
export function useArgoDiffReveal() {
  const cluster = useSelectedCluster();
  return useMutation({
    mutationFn: (ref: ArgoRef) =>
      api
        .post<ArgoDiff>(`${argoBase}/${ref.namespace}/${ref.name}/diff/reveal${clusterSuffix(cluster)}`)
        .then(assertSuccess),
    meta: { inlineError: true },
  });
}

export function useArgoSettings() {
  const cluster = useSelectedCluster();
  return useQuery({
    queryKey: [...GITOPS_KEY, 'argocd-settings', cluster],
    queryFn: () =>
      api.get<ArgoSettings>('/kubernetes/gitops/argocd/settings', clusterParams(cluster)).then(assertSuccess),
  });
}

export function useFluxObjects() {
  const cluster = useSelectedCluster();
  return useQuery({
    queryKey: [...GITOPS_KEY, 'flux', cluster],
    queryFn: () => api.get<FluxList>(fluxBase, clusterParams(cluster)).then(assertSuccess),
    refetchInterval: POLL_MS,
  });
}

export function useArgoSync() {
  const { t } = useTranslation('kubernetes');
  const cluster = useSelectedCluster();
  const invalidate = useInvalidateGitOps();
  return useMutation({
    mutationFn: ({ namespace, name: appName, via, revision, prune }: ArgoSyncVars) =>
      api
        .post(`${argoBase}/${namespace}/${appName}/sync${clusterSuffix(cluster)}`, { via, revision, prune })
        .then(assertSuccess),
    meta: { success: t('gitops.toast.synced'), inlineError: true },
    onSuccess: invalidate,
  });
}

export function useArgoRefresh() {
  const { t } = useTranslation('kubernetes');
  const cluster = useSelectedCluster();
  const invalidate = useInvalidateGitOps();
  return useMutation({
    mutationFn: ({ namespace, name: appName, hard }: ArgoRef & { hard: boolean }) =>
      api.post(`${argoBase}/${namespace}/${appName}/refresh${clusterSuffix(cluster)}`, { hard }).then(assertSuccess),
    meta: { success: t('gitops.toast.refreshed') },
    onSuccess: invalidate,
  });
}

function useFluxAction(action: 'reconcile' | 'suspend' | 'resume', successKey: string, inlineError: boolean) {
  const { t } = useTranslation('kubernetes');
  const cluster = useSelectedCluster();
  const invalidate = useInvalidateGitOps();
  return useMutation({
    mutationFn: ({ kind, namespace, name: objectName }: FluxRef) =>
      api.post(`${fluxBase}/${kind}/${namespace}/${objectName}/${action}${clusterSuffix(cluster)}`).then(assertSuccess),
    meta: { success: t(successKey), inlineError },
    onSuccess: invalidate,
  });
}

export function useFluxReconcile() {
  return useFluxAction('reconcile', 'gitops.toast.reconciled', false);
}

// Suspend runs from a confirm dialog that shows its own error, so the toast stays quiet.
export function useFluxSuspend() {
  return useFluxAction('suspend', 'gitops.toast.suspended', true);
}

export function useFluxResume() {
  return useFluxAction('resume', 'gitops.toast.resumed', false);
}

export function useSaveArgoSettings() {
  const { t } = useTranslation('kubernetes');
  const cluster = useSelectedCluster();
  const invalidate = useInvalidateGitOps();
  return useMutation({
    mutationFn: (input: ArgoSettingsInput) =>
      api.put<ArgoSettings>(`/kubernetes/gitops/argocd/settings${clusterSuffix(cluster)}`, input).then(assertSuccess),
    meta: { success: t('gitops.toast.settingsSaved'), inlineError: true },
    onSuccess: invalidate,
  });
}

export function useRemoveArgoSettings() {
  const { t } = useTranslation('kubernetes');
  const cluster = useSelectedCluster();
  const invalidate = useInvalidateGitOps();
  return useMutation({
    mutationFn: () => api.del('/kubernetes/gitops/argocd/settings', clusterParams(cluster)).then(assertSuccess),
    meta: { success: t('gitops.toast.settingsRemoved') },
    onSuccess: invalidate,
  });
}
