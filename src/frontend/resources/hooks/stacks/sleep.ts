// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

import { useMutation, useQuery, useQueryClient } from '@tanstack/react-query';
import { useTranslation } from 'react-i18next';
import { api } from '@core/api/client';
import { assertSuccess } from '@resources/utils/api-mutation';
import { useEnvironmentStore } from '@resources/stores/environment';
import type { SleepPolicy, SleepView } from '@resources/types/stack-sleep';

const sleepPath = (stackName: string) => `/stack-sleep/stacks/${encodeURIComponent(stackName)}`;

/** A stack's sleep policy and state. It refreshes while the tab is open so a sleep or wake shows up. */
export function useStackSleep(stackName: string | null) {
  const envId = useEnvironmentStore((s) => s.currentId);
  return useQuery({
    queryKey: ['stack-sleep', stackName],
    queryFn: () => api.get<SleepView>(sleepPath(stackName ?? ''), envId ? { env: envId } : {}).then(assertSuccess),
    enabled: !!stackName,
    refetchInterval: 15_000,
  });
}

export function useSaveSleepPolicy() {
  const queryClient = useQueryClient();
  const envId = useEnvironmentStore((s) => s.currentId);
  const { t } = useTranslation('stacks');
  return useMutation({
    mutationFn: (policy: SleepPolicy) =>
      api.put<unknown>(`${sleepPath(policy.stackName)}${envId ? `?env=${envId}` : ''}`, policy).then(assertSuccess),
    meta: { success: t('sleep.saved') },
    onSuccess: () => {
      void queryClient.invalidateQueries({ queryKey: ['stack-sleep'] });
    },
  });
}

export function useWakeStack() {
  const queryClient = useQueryClient();
  const envId = useEnvironmentStore((s) => s.currentId);
  const { t } = useTranslation('stacks');
  return useMutation({
    mutationFn: (stackName: string) =>
      api.post<unknown>(`${sleepPath(stackName)}/wake${envId ? `?env=${envId}` : ''}`, {}).then(assertSuccess),
    meta: { success: t('sleep.woken') },
    onSuccess: () => {
      void queryClient.invalidateQueries({ queryKey: ['stack-sleep'] });
      void queryClient.invalidateQueries({ queryKey: ['stack-deploys'] });
    },
  });
}
