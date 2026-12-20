// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

import { useQuery, useMutation, useQueryClient } from '@tanstack/react-query';
import { useTranslation } from 'react-i18next';
import { api, type PaginatedData } from '@core/api/client';

import { assertSuccess } from '@resources/utils/api-mutation';
import { useEnvironmentStore } from '@resources/stores/environment';

import type { DeployHooks, DeployHooksView, DeployRecord, HookWorkflowChoice } from '@resources/types/stack-hooks';

export const DEPLOY_IN_FLIGHT: ReadonlySet<string> = new Set(['before_hook', 'deploying']);

export function useStackDeployHooks(stackName: string | null) {
  const envId = useEnvironmentStore((s) => s.currentId);
  return useQuery({
    queryKey: ['stack-hooks', stackName],
    queryFn: () =>
      api.get<DeployHooksView>(`/stacks/${stackName}/hooks`, envId ? { env: envId } : {}).then(assertSuccess),
    enabled: !!stackName,
  });
}

export function useUpdateStackDeployHooks() {
  const queryClient = useQueryClient();
  const envId = useEnvironmentStore((s) => s.currentId);
  const { t } = useTranslation('stacks');
  return useMutation({
    mutationFn: ({ stackName, hooks }: { stackName: string; hooks: DeployHooks }) =>
      api.put<DeployHooksView>(`/stacks/${stackName}/hooks${envId ? `?env=${envId}` : ''}`, hooks).then(assertSuccess),
    meta: { success: t('hooks.saved') },
    onSuccess: () => {
      void queryClient.invalidateQueries({ queryKey: ['stack-hooks'] });
    },
  });
}

/**
 * The stack's deploy history. It polls every two seconds while a deploy is in flight, so the
 * "running before-deploy hook" step shows up and clears without a manual refresh, and slowly otherwise.
 * `following` polls fast too, for a caller that waits for a deploy it just started to appear.
 */
export function useStackDeploys(stackName: string | null, enabled = true, following = false) {
  const envId = useEnvironmentStore((s) => s.currentId);
  return useQuery({
    queryKey: ['stack-deploys', stackName],
    queryFn: () =>
      api.get<DeployRecord[]>(`/stacks/${stackName}/deploys`, envId ? { env: envId } : {}).then(assertSuccess),
    enabled: enabled && !!stackName,
    refetchInterval: (query) => {
      const latest = query.state.data?.[0];
      return following || (latest && DEPLOY_IN_FLIGHT.has(latest.status)) ? 2_000 : 15_000;
    },
  });
}

/** The workflows a hook may name; the list needs workflows.view, so the caller passes whether it holds it. */
export function useHookWorkflows(enabled: boolean) {
  const envId = useEnvironmentStore((s) => s.currentId);
  return useQuery({
    queryKey: ['stack-hook-workflows', envId],
    queryFn: () =>
      api
        .get<PaginatedData<HookWorkflowChoice>>('/workflows', { per_page: '100', ...(envId ? { env: envId } : {}) })
        .then((r) => assertSuccess(r)?.items ?? []),
    enabled,
  });
}
