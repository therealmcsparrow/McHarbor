// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

import { useMutation, useQuery, useQueryClient } from '@tanstack/react-query';
import { useTranslation } from 'react-i18next';
import { api } from '@core/api/client';
import { assertSuccess } from '@resources/utils/api-mutation';
import { useEnvironmentId } from '../host-env';
import type { KubeInput, KubeReport, Pod, PodAction, PodmanStatus } from '../types';

const KEY = 'podman';

function envQuery(envId: string): string {
  return `?env=${encodeURIComponent(envId)}`;
}

export function usePodmanStatus() {
  const envId = useEnvironmentId();
  return useQuery({
    queryKey: [KEY, 'status', envId],
    queryFn: () => api.get<PodmanStatus>('/podman/status', { env: envId }).then(assertSuccess),
    enabled: envId !== '',
  });
}

export function usePods(enabled: boolean) {
  const envId = useEnvironmentId();
  return useQuery({
    queryKey: [KEY, 'pods', envId],
    queryFn: () => api.get<Pod[]>('/podman/pods', { env: envId }).then((r) => assertSuccess(r) ?? []),
    enabled: enabled && envId !== '',
    refetchInterval: 15_000,
  });
}

export function useGeneratedKube(podName: string | null) {
  const envId = useEnvironmentId();
  return useQuery({
    queryKey: [KEY, 'kube', envId, podName],
    queryFn: () =>
      api
        .get<{ yaml: string }>(`/podman/kube/generate/${encodeURIComponent(podName ?? '')}`, { env: envId })
        .then(assertSuccess),
    enabled: envId !== '' && podName !== null,
  });
}

function useInvalidate() {
  const queryClient = useQueryClient();
  return () => queryClient.invalidateQueries({ queryKey: [KEY] });
}

export function usePodAction() {
  const { t } = useTranslation('podman');
  const envId = useEnvironmentId();
  const invalidate = useInvalidate();
  return useMutation({
    mutationFn: ({ name: podName, action }: { name: string; action: PodAction }) =>
      api
        .post(`/podman/pods/${encodeURIComponent(podName)}/${action}${envQuery(envId)}`, {})
        .then(assertSuccess),
    meta: { success: t('toast.actionDone'), error: t('toast.actionFailed') },
    onSuccess: invalidate,
  });
}

export function useRemovePod() {
  const { t } = useTranslation('podman');
  const envId = useEnvironmentId();
  const invalidate = useInvalidate();
  return useMutation({
    mutationFn: ({ name: podName, force }: { name: string; force: boolean }) =>
      api.del(`/podman/pods/${encodeURIComponent(podName)}`, { env: envId, force: String(force) }).then(assertSuccess),
    meta: { success: t('toast.removed'), error: t('toast.removeFailed') },
    onSuccess: invalidate,
  });
}

export function usePlayKube() {
  const { t } = useTranslation('podman');
  const envId = useEnvironmentId();
  const invalidate = useInvalidate();
  return useMutation({
    mutationFn: (input: KubeInput) =>
      api.post<KubeReport>(`/podman/kube/play${envQuery(envId)}`, input).then(assertSuccess),
    meta: { success: t('toast.played'), error: t('toast.playFailed') },
    onSuccess: invalidate,
  });
}

export function useDownKube() {
  const { t } = useTranslation('podman');
  const envId = useEnvironmentId();
  const invalidate = useInvalidate();
  return useMutation({
    mutationFn: (input: KubeInput) =>
      api.post<KubeReport>(`/podman/kube/down${envQuery(envId)}`, input).then(assertSuccess),
    meta: { success: t('toast.tornDown'), error: t('toast.downFailed') },
    onSuccess: invalidate,
  });
}
