// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

import { useMutation, useQuery, useQueryClient } from '@tanstack/react-query';
import { useTranslation } from 'react-i18next';
import { api, type PaginatedData } from '@core/api/client';
import { assertSuccess } from '@resources/utils/api-mutation';
import type { ContainerUpdateRunner, RunStartResult, UpdateHistoryRow } from './updates-types';
import { updatesKeys } from './queryKeys';

export function useContainerUpdateRunner() {
  return useQuery({
    queryKey: updatesKeys.runner,
    queryFn: () => api.get<ContainerUpdateRunner>('/updates/runner').then(assertSuccess),
  });
}

export function useSetContainerUpdateRunner() {
  const queryClient = useQueryClient();
  const { t } = useTranslation('settings');
  return useMutation({
    mutationFn: (enabled: boolean) =>
      api.put<ContainerUpdateRunner>('/updates/runner', { enabled }).then(assertSuccess),
    meta: { error: t('updates.runner.saveFailed') },
    onSuccess: (data) => {
      queryClient.setQueryData(updatesKeys.runner, data);
    },
  });
}

export function useRunUpdatePolicy() {
  const queryClient = useQueryClient();
  const { t } = useTranslation('settings');
  return useMutation({
    mutationFn: (id: string) => api.post<RunStartResult>(`/updates/${id}/run`, {}).then(assertSuccess),
    meta: {
      success: (data: unknown) =>
        (data as RunStartResult | undefined)?.alreadyRunning
          ? t('updates.run.alreadyRunning')
          : t('updates.run.started'),
      error: t('updates.run.failed'),
    },
    onSuccess: (_data, id) => {
      void queryClient.invalidateQueries({ queryKey: updatesKeys.history(id) });
      void queryClient.invalidateQueries({ queryKey: updatesKeys.policies });
    },
  });
}

export function useUpdatePolicyHistory(policyId: string, enabled: boolean) {
  return useQuery({
    queryKey: updatesKeys.history(policyId),
    queryFn: () =>
      api
        .get<PaginatedData<UpdateHistoryRow>>(`/updates/${policyId}/history?perPage=50`)
        .then(assertSuccess)
        .then((d) => d.items ?? []),
    enabled,
  });
}

export function useApplyHeldUpdate(policyId: string) {
  const queryClient = useQueryClient();
  const { t } = useTranslation('settings');
  return useMutation({
    mutationFn: (historyId: string) =>
      api.post<UpdateHistoryRow>(`/updates/${policyId}/history/${historyId}/apply`, {}).then(assertSuccess),
    meta: { success: t('updates.history.applied'), error: t('updates.history.applyFailed') },
    onSuccess: () => {
      void queryClient.invalidateQueries({ queryKey: updatesKeys.history(policyId) });
      void queryClient.invalidateQueries({ queryKey: updatesKeys.policies });
    },
  });
}
