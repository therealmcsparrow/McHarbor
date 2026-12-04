// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

import { useMutation, useQuery, useQueryClient } from '@tanstack/react-query';
import { useTranslation } from 'react-i18next';
import { api } from '@core/api/client';
import { assertSuccess } from '@resources/utils/api-mutation';
import type {
  BalanceApplyResult,
  BalanceGroup,
  BalanceGroupInput,
  BalanceHistoryMove,
  BalancePlan,
  BalanceRule,
  BalanceRuleInput,
} from '../types-balance';
import type { ComputeHost } from './useMigration';

const KEYS = {
  groups: ['vm-balancing', 'groups'] as const,
  plan: (id: string) => ['vm-balancing', 'plan', id] as const,
  rules: (id: string) => ['vm-balancing', 'rules', id] as const,
  moves: (id: string) => ['vm-balancing', 'moves', id] as const,
};

function invalidateGroup(queryClient: ReturnType<typeof useQueryClient>, id?: string) {
  void queryClient.invalidateQueries({ queryKey: KEYS.groups });
  if (id) {
    void queryClient.invalidateQueries({ queryKey: KEYS.plan(id) });
    void queryClient.invalidateQueries({ queryKey: KEYS.rules(id) });
    void queryClient.invalidateQueries({ queryKey: KEYS.moves(id) });
  }
}

export function useBalanceGroups() {
  return useQuery({
    queryKey: KEYS.groups,
    queryFn: async () => assertSuccess(await api.get<BalanceGroup[]>('/vm-balancing/groups')) ?? [],
  });
}

/** Hosts a group can contain: compute turned on, whether or not the agent is reachable now. */
export function useBalanceHosts() {
  return useQuery({
    queryKey: ['compute', 'environments'],
    queryFn: async () => assertSuccess(await api.get<ComputeHost[]>('/compute/environments')) ?? [],
    select: (hosts: ComputeHost[]) => hosts.filter((host) => host.computeEnabled),
  });
}

/** The group's recommendation, recomputed on demand and never polled: it reads live agent state. */
export function useBalancePlan(id: string, enabled: boolean) {
  return useQuery({
    queryKey: KEYS.plan(id),
    enabled: enabled && Boolean(id),
    staleTime: 0,
    queryFn: async () => assertSuccess(await api.get<BalancePlan>(`/vm-balancing/groups/${id}/plan`)),
  });
}

export function useBalanceRules(id: string) {
  return useQuery({
    queryKey: KEYS.rules(id),
    enabled: Boolean(id),
    queryFn: async () => assertSuccess(await api.get<BalanceRule[]>(`/vm-balancing/groups/${id}/rules`)) ?? [],
  });
}

export function useBalanceMoves(id: string) {
  return useQuery({
    queryKey: KEYS.moves(id),
    enabled: Boolean(id),
    refetchInterval: 10_000,
    queryFn: async () => assertSuccess(await api.get<BalanceHistoryMove[]>('/vm-balancing/moves', { group: id })) ?? [],
  });
}

export function useSaveBalanceGroup() {
  const queryClient = useQueryClient();
  return useMutation({
    mutationFn: async (input: { id?: string; body: BalanceGroupInput }) =>
      input.id
        ? assertSuccess(await api.put<BalanceGroup>(`/vm-balancing/groups/${input.id}`, input.body))
        : assertSuccess(await api.post<BalanceGroup>('/vm-balancing/groups', input.body)),
    onSuccess: (group) => invalidateGroup(queryClient, group?.id),
  });
}

export function useDeleteBalanceGroup() {
  const queryClient = useQueryClient();
  return useMutation({
    mutationFn: async (id: string) => assertSuccess(await api.del(`/vm-balancing/groups/${id}`)),
    onSuccess: (_data, id) => invalidateGroup(queryClient, id),
  });
}

export function useApplyBalance() {
  const queryClient = useQueryClient();
  const { t } = useTranslation('vm');
  return useMutation({
    meta: { error: t('balancing.plan.applyFailed') },
    mutationFn: async (input: { id: string; moves: { vmId: string; to: string }[] }) =>
      assertSuccess(
        await api.post<BalanceApplyResult>(`/vm-balancing/groups/${input.id}/apply`, { moves: input.moves }),
      ),
    onSuccess: (_result, input) => invalidateGroup(queryClient, input.id),
  });
}

export function useSaveBalanceRule() {
  const queryClient = useQueryClient();
  return useMutation({
    mutationFn: async (input: { groupId: string; ruleId?: string; body: BalanceRuleInput }) =>
      input.ruleId
        ? assertSuccess(
            await api.put<BalanceRule>(`/vm-balancing/groups/${input.groupId}/rules/${input.ruleId}`, input.body),
          )
        : assertSuccess(await api.post<BalanceRule>(`/vm-balancing/groups/${input.groupId}/rules`, input.body)),
    onSuccess: (_rule, input) => invalidateGroup(queryClient, input.groupId),
  });
}

export function useDeleteBalanceRule() {
  const queryClient = useQueryClient();
  return useMutation({
    mutationFn: async (input: { groupId: string; ruleId: string }) =>
      assertSuccess(await api.del(`/vm-balancing/groups/${input.groupId}/rules/${input.ruleId}`)),
    onSuccess: (_data, input) => invalidateGroup(queryClient, input.groupId),
  });
}
