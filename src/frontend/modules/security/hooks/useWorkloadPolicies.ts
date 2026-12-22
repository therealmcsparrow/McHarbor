// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

import { useMutation, useQuery, useQueryClient } from '@tanstack/react-query';
import { useTranslation } from 'react-i18next';
import { api } from '@core/api/client';
import { assertSuccess } from '@resources/utils/api-mutation';
import type { APIKeyGrantOptions } from './useAPIKeys';

export type IssuerPreset = 'github' | 'gitlab' | 'custom';

export const ISSUER_PRESETS: Record<Exclude<IssuerPreset, 'custom'>, string> = {
  github: 'https://token.actions.githubusercontent.com',
  gitlab: 'https://gitlab.com',
};

export type ClaimRule = { claim: string; pattern: string };

export type WorkloadPolicy = {
  id: string;
  name: string;
  description: string;
  issuerPreset: IssuerPreset;
  issuer: string;
  audience: string;
  claimRules: ClaimRule[];
  roleIds: string[];
  scopes: string[];
  environmentIds: string[];
  ttlMinutes: number;
  /** How long after its iat a token may still be exchanged: 60 by default, 360 at most. */
  maxTokenAgeMinutes: number;
  enabled: boolean;
  revision: number;
  principalId: string;
  principalUsername: string;
  createdBy: string;
  createdByUsername: string;
  lastExchangeAt: string | null;
  createdAt: string;
  updatedAt: string;
};

export type WorkloadPolicyInput = Pick<
  WorkloadPolicy,
  | 'name'
  | 'description'
  | 'issuerPreset'
  | 'issuer'
  | 'audience'
  | 'claimRules'
  | 'roleIds'
  | 'scopes'
  | 'environmentIds'
  | 'ttlMinutes'
  | 'maxTokenAgeMinutes'
  | 'enabled'
>;

const policiesKey = ['api-keys', 'workload-policies'] as const;

export function useWorkloadPolicies(enabled: boolean) {
  return useQuery({
    queryKey: policiesKey,
    queryFn: () => api.get<WorkloadPolicy[]>('/api-keys/workload-policies').then((r) => assertSuccess(r) ?? []),
    enabled,
  });
}

/** The grant options plus the audience the server fills in when the field is left empty. */
export type WorkloadPolicyOptions = APIKeyGrantOptions & { defaultAudience: string };

/** Roles, environments and permissions the caller may grant, gated by api_keys.workload.manage. */
export function useWorkloadPolicyOptions(enabled: boolean) {
  return useQuery({
    queryKey: [...policiesKey, 'options'],
    queryFn: () => api.get<WorkloadPolicyOptions>('/api-keys/workload-policies/options').then(assertSuccess),
    enabled,
    staleTime: 60_000,
  });
}

/** Create when id is absent, otherwise replace; a replace revokes the policy's live keys. */
export function useSaveWorkloadPolicy() {
  const queryClient = useQueryClient();
  const { t } = useTranslation('security');
  return useMutation({
    mutationFn: ({ id, body }: { id?: string; body: WorkloadPolicyInput }) =>
      (id
        ? api.put<WorkloadPolicy>(`/api-keys/workload-policies/${encodeURIComponent(id)}`, body)
        : api.post<WorkloadPolicy>('/api-keys/workload-policies', body)
      ).then(assertSuccess),
    meta: { success: () => t('workloadIdentity.toast.saved') },
    onSuccess: () => {
      void queryClient.invalidateQueries({ queryKey: ['api-keys'] });
    },
  });
}

export function useDeleteWorkloadPolicy() {
  const queryClient = useQueryClient();
  const { t } = useTranslation('security');
  return useMutation({
    mutationFn: (id: string) => api.del(`/api-keys/workload-policies/${encodeURIComponent(id)}`).then(assertSuccess),
    meta: { success: () => t('workloadIdentity.toast.deleted') },
    onSuccess: () => {
      void queryClient.invalidateQueries({ queryKey: ['api-keys'] });
    },
  });
}

/** Must equal SudoScopeWorkloadPolicy in core/auth/sudo.go, which the policy routes check. */
export const WORKLOAD_POLICY_SUDO_SCOPE = 'api_keys.workload_policy';

/** Opens a five-minute step-up window for scope; the workload policy scope unless told otherwise. */
export function useWorkloadPolicyStepUp(scope: string = WORKLOAD_POLICY_SUDO_SCOPE) {
  return useMutation({
    mutationFn: ({ password, totpCode }: { password?: string; totpCode?: string }) =>
      api.post<{ expiresAt: string }>('/auth/sudo', { scope, password, totpCode }).then(assertSuccess),
    // The step-up dialog shows the refusal inline.
    meta: { inlineError: true },
  });
}
